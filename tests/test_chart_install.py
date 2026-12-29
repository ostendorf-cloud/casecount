# SPDX-License-Identifier: Elastic-2.0
"""Exercise the installation plan without a container engine."""

import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import Mock, patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
import chart_install as ci


class Install(unittest.TestCase):
    def test_compose_build_targets_image_producers(self) -> None:
        with (
            patch.dict(os.environ),
            patch.object(subprocess, "check_output", return_value="postgres\n"),
            patch.object(subprocess, "run", return_value=Mock(returncode=0)) as build,
            patch.object(ci, "free_port", return_value=6444),
            patch.object(ci, "run_install") as install,
        ):

            def check_staged(*args: object) -> int:
                chart = Path(str(args[2])) / ci.PROJECT
                api = (chart / "templates/deployment-api.yaml").read_text(encoding="utf-8")
                self.assertIn(ci.STUB_IMAGE, api)
                self.assertIn(ci.CURL_SOURCE, api)
                return 0

            install.side_effect = check_staged
            self.assertEqual(ci.main(["chart_install.py", "docker compose"]), 0)
        build.assert_called_once()
        self.assertEqual(
            build.call_args.args[0],
            ["docker", "compose", "--profile", "app", "build", "migrate", "app", "oidc-stub"],
        )

    def test_helm_waits_with_loopback_containers_already_present(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            chart = Path(directory) / ci.PROJECT
            template = Path("templates/deployment-api.yaml")
            original = (ci.CHART / template).read_text(encoding="utf-8")
            ci.stage_chart(Path(directory))
            plan = ci.steps("docker", "test", directory, 6444, "postgres")
            for action in ("install", "upgrade"):
                with self.subTest(action=action):
                    cmd = next(s.command for s in plan if s.command[:2] == ["helm", action])
                    for flag in ("--wait", "--wait-for-jobs", "--rollback-on-failure"):
                        self.assertIn(flag, cmd)
                    self.assertEqual(Path(cmd[3]), chart)
                    staged = (chart / template).read_text(encoding="utf-8")
                    for container in ("issuer", "browser", "api"):
                        self.assertIn(f"        - name: {container}\n", staged)
            self.assertEqual((ci.CHART / template).read_text(encoding="utf-8"), original)

    def test_database_wait_runs_in_each_staged_database_client_pod(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            ci.stage_chart(Path(directory))
            for name, role in (("job-migrate", "migrate"), ("deployment-api", "app")):
                path = Path(f"templates/{name}.yaml")
                staged = (Path(directory) / ci.PROJECT / path).read_text()
                self.assertIn("      initContainers:", staged)
                wait, main = staged.split("      containers:\n")
                self.assertIn(ci.POSTGRES_IMAGE, wait)
                self.assertIn(ci.DATABASE_HOST, wait)
                self.assertIn(f"casecount_{role}", wait)
                self.assertNotIn(ci.POSTGRES_IMAGE, main)
                self.assertNotIn(ci.POSTGRES_IMAGE, (ci.CHART / path).read_text())

    def test_database_wait_retries_and_fails_closed(self) -> None:
        fake = 'sleep() { echo retry; }\ntarget=$1\npsql() { [ "$attempt" = "$target" ]; }\n'
        for target, status, retries in ((3, 0, 2), (0, 1, 5)):
            result = subprocess.run(
                ["sh", "-c", fake + ci.DATABASE_WAIT, "wait", str(target)],
                capture_output=True,
                text=True,
                timeout=5,
            )
            self.assertEqual(result.returncode, status)
            self.assertEqual(result.stdout.count("retry"), retries)

    def test_build_inputs_and_hook_order(self):
        plan = ci.steps("docker", "test", "tmp", 6444, "postgres")
        commands = [" ".join(step.command) for step in plan]
        install = next(i for i, s in enumerate(plan) if s.label == "install")
        before = "\n".join(commands[:install])
        for image in (ci.IMAGE, ci.APP_IMAGE, ci.STUB_IMAGE):
            self.assertIn(
                f"docker save --output tmp/{image.split('/')[1].split(':')[0]}.tar", before
            )
        self.assertIn("roles.sql=", before)
        self.assertIn("casecount_migrate@", before)
        self.assertIn("casecount-oidc", before)
        self.assertEqual(
            [cmd.split()[1] for cmd in commands if cmd.startswith("helm ")],
            ["install", "test", "upgrade", "test"],
        )
        self.assertEqual(sum("select name from businesses" in c for c in commands), 2)
        self.assertEqual(sum("v1/me" in c for c in commands), 2)
        self.assertEqual(sum("role=unrelated" in c for c in commands), 4)
        self.assertEqual(sum("9090/metrics" in c for c in commands), 6)

    def test_http_probes_use_the_pinned_helm_test_image(self) -> None:
        hooks = (ci.CHART / "templates/tests").glob("*.yaml")
        self.assertTrue(any(ci.CURL_SOURCE in hook.read_text() for hook in hooks))
        for step in ci.helm_steps("config"):
            if "run" in step.command and "http" in step.command:
                self.assertIn(f"--image={ci.CURL_SOURCE}", step.command)
                self.assertIn("--image-pull-policy=IfNotPresent", step.command)

    def test_policy_controls_precede_denials(self) -> None:
        probes = [s for s in ci.helm_steps("config") if "run" in s.command]
        outside = [s for s in probes if "default" in s.command]
        self.assertEqual(len(outside), 7)
        self.assertEqual(outside[0].command[-2], ci.DATABASE_HOST)
        for denial in outside:
            self.assertEqual(denial.command[-1], "deny")
            self.assertEqual(denial.retries, 0)
            control = probes[probes.index(denial) - 1].command
            self.assertIn(ci.NAMESPACE, control)
            self.assertEqual(control[-1], "allow")
            self.assertEqual(
                control[control.index("run") : -1], denial.command[denial.command.index("run") : -1]
            )

    def test_probe_retries_inside_one_pod(self) -> None:
        fake = """
        sleep() { echo retry; }
        cat() { echo body; }
        getent() { return 0; }
        pg_isready() { [ "$attempt" = "$success" ] && return 0; return 2; }
        curl() {
            if [ "$attempt" = "$success" ]; then echo 1; return 0; fi
            echo 0
            return "$failure"
        }
        success=$4
        failure=$5
        """
        for protocol in ("http", "postgres"):
            for mode, success, failure, status, retries in [
                ("allow", 3, 7, 0, 2),
                ("deny", 3, 7, 1, 2),
                ("deny", 0, 28, 0, 5),
                ("allow", 0, 28, 1, 5),
            ]:
                result = subprocess.run(
                    [
                        "sh",
                        "-c",
                        fake + ci.PROBE,
                        "probe",
                        protocol,
                        "host",
                        mode,
                        str(success),
                        str(failure),
                    ],
                    capture_output=True,
                    text=True,
                    timeout=5,
                )
                self.assertEqual(result.returncode, status, result.stderr)
                self.assertEqual(result.stdout.count("retry"), retries)
        for failure in (6, 22):
            result = subprocess.run(
                ["sh", "-c", fake + ci.PROBE, "probe", "http", "host", "deny", "0", str(failure)],
                capture_output=True,
                timeout=5,
            )
            self.assertNotEqual(result.returncode, 0)

    def test_missing_or_failed_hook_fails_each_test(self) -> None:
        plan = ci.helm_steps("config")
        tests = [i for i, step in enumerate(plan) if step.command[:2] == ["helm", "test"]]
        self.assertEqual(len(tests), 2)
        for index in tests:
            phase = plan[index + 1]
            self.assertIn("pod/casecount-test", phase.command)
            self.assertIn("jsonpath={.status.phase}", phase.command)
            for answer in ((1, ""), (0, "Failed"), (0, "Succeeded")):
                capture = Mock(return_value=answer)
                self.assertEqual(
                    ci.run_step(phase, Mock(), capture, Mock(), Mock()), answer == (0, "Succeeded")
                )
                capture.assert_called_once_with(phase.command)

    def test_teardown_on_success_and_failure(self):
        plan = ci.steps("docker", "test", "tmp", 6444, "postgres")

        for fail in (True, False):
            calls = []

            answers = iter(
                s.expect or s.contains or "https://127.0.0.1:6443"
                for s in plan
                if s.expect or s.contains or s.write_to
            )

            def run(command, calls=calls, fail=fail):
                calls.append(command)
                return int(fail and command[:2] == ["helm", "upgrade"])

            write = Mock()
            status = ci.run_install(
                "docker",
                "test",
                "tmp",
                6444,
                "postgres",
                run,
                lambda _command, answers=answers: (0, next(answers)),
                write,
                lambda _: None,
            )
            self.assertEqual(status, int(fail))
            write.assert_called_once_with("tmp/kubeconfig", "https://127.0.0.1:6444")
            self.assertEqual(calls[-1], ["docker", "rm", "--force", "--volumes", "test"])
