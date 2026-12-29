# SPDX-License-Identifier: Elastic-2.0
"""Exercise the installation plan without a container engine."""

import sys
import unittest
from pathlib import Path
from unittest.mock import Mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
import chart_install as ci


class Install(unittest.TestCase):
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
        self.assertEqual(sum("9090/metrics" in c for c in commands), 4)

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
