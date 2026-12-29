# SPDX-License-Identifier: Elastic-2.0
"""Install and upgrade in a disposable k3s cluster with ingress policy enforcement."""

from __future__ import annotations

import os
import platform
import secrets
import shlex
import shutil
import socket
import subprocess
import sys
import tempfile
import textwrap
import time
from collections.abc import Callable, Sequence
from dataclasses import dataclass
from pathlib import Path

PROJECT = "casecount"

ROOT = Path(__file__).resolve().parent.parent
CHART = ROOT / "charts" / PROJECT
NAMESPACE = PROJECT
# PostgreSQL runs in its own namespace.
BACKING_NAMESPACE = f"{PROJECT}-backing"
RELEASE = PROJECT
# The Services of the chart.
API = f"{RELEASE}-api"
APP = f"{RELEASE}-app"
# The cluster image, by tag and digest.
K3S_IMAGE = (
    "rancher/k3s:v1.37.4-k3s1@"
    "sha256:df13d70f3ae9f8b4fc60516ef6c78d6f7da7367e41016611ed9a7f2e9b804f9a"
)
# Compose builds these images. The engines name them differently (Podman adds localhost/), so the
# check tags each as localhost/<name>:local and loads that name into the cluster.
BUILT_IMAGES = tuple(f"{PROJECT}-{name}:local" for name in ("api", "app", "stub"))
IMAGE, APP_IMAGE, STUB_IMAGE = (f"localhost/{built}" for built in BUILT_IMAGES)
POSTGRES_IMAGE = f"localhost/{PROJECT}-ci-postgres:local"
CURL_SOURCE = (
    "docker.io/curlimages/curl:8.24.0@sha256:"
    "7e4453d5b75226300a567e6b7b865d8c0da503d1550bbf5cd57849d69c8d9d4c"
)
CURL_IMAGE = f"localhost/{PROJECT}-ci-curl:local"
# The database as the pods of the chart reach it.
DATABASE_HOST = f"postgres.{BACKING_NAMESPACE}"
DATABASE = f"{DATABASE_HOST}:5432/casecount?sslmode=disable"
ROLES_FILE = ROOT / "build" / "postgres" / "roles.sql"
# The disposable database accepts the three roles without passwords.
DATABASES = {"database": "app", "database-accounts": "accounts", "database-owner": "migrate"}

Runner = Callable[[Sequence[str]], int]
Capture = Callable[[Sequence[str]], tuple[int, str]]
Writer = Callable[[str, str], None]


@dataclass(frozen=True)
class Step:
    """One command. With expect the output of the command must equal it, with contains it must
    hold it. With retries a failing command runs again after
    a pause. With write_to the output goes to that file, after the text of replace (old, new) is
    swapped."""

    label: str
    command: list[str]
    expect: str | None = None
    contains: str | None = None
    retries: int = 0
    write_to: str | None = None
    replace: tuple[str, str] | None = None


def engine_of(compose: str) -> str:
    """Returns the container engine, the first word of the Compose command."""
    return shlex.split(compose)[0]


def save_command(engine: str, image: str, archive: str, machine: str) -> list[str]:
    """Saves one image to an archive. Docker saves only the platform of the cluster: an image
    pulled by digest has no content for the other platforms, and the import would fail."""
    command = [engine, "save", "--output", archive]
    if engine == "docker":
        arch = {"x86_64": "amd64", "amd64": "amd64", "arm64": "arm64", "aarch64": "arm64"}.get(
            machine.lower(), machine
        )
        command += ["--platform", f"linux/{arch}"]
    return [*command, image]


def cluster_name(pid: int) -> str:
    return f"{RELEASE}-chart-{pid}"


def free_port() -> int:
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return int(sock.getsockname()[1])


def cluster_command(engine: str, name: str, port: int) -> list[str]:
    """Starts k3s. Traefik, the load balancer and the metrics server are off: the check needs none
    of them. The network policy controller, the storage class and the DNS stay on."""
    return [
        engine, "run", "--detach", "--name", name, "--privileged",
        "--tmpfs", "/run", "--tmpfs", "/var/run",
        "--publish", f"127.0.0.1:{port}:6443",
        K3S_IMAGE, "server",
        "--disable=traefik", "--disable=servicelb", "--disable=metrics-server",
        "--tls-san=127.0.0.1", "--write-kubeconfig-mode=644",
    ]  # fmt: skip


def image_steps(engine: str, name: str, archive_dir: str, image: str) -> list[Step]:
    """Loads one image of the host into the cluster."""
    file = image.split("/")[-1].split(":")[0] + ".tar"
    archive = str(Path(archive_dir) / file)
    return [
        Step(f"save {image}", save_command(engine, image, archive, platform.machine())),
        Step(f"copy {image}", [engine, "cp", archive, f"{name}:/tmp/{file}"]),
        Step(
            f"import {image}",
            [engine, "exec", name, "ctr", "--namespace", "k8s.io", "images", "import",
             f"/tmp/{file}"],
        ),
    ]  # fmt: skip


def setup_steps(engine: str, name: str, archive_dir: str, port: int, postgres: str) -> list[Step]:
    """The cluster, the images, the namespace, the Secrets, the database."""
    kubeconfig = str(Path(archive_dir) / "kubeconfig")
    kubectl = ["kubectl", "--kubeconfig", kubeconfig]
    namespaced = [*kubectl, "--namespace", NAMESPACE]
    backing = [*kubectl, "--namespace", BACKING_NAMESPACE]
    images: list[Step] = [
        *(
            Step(f"tag localhost/{built}", [engine, "tag", built, f"localhost/{built}"])
            for built in BUILT_IMAGES
        ),
        Step("pull the database", [engine, "pull", postgres]),
        Step("tag the database", [engine, "tag", postgres, POSTGRES_IMAGE]),
        Step("pull curl", [engine, "pull", CURL_SOURCE]),
        Step("tag curl", [engine, "tag", CURL_SOURCE, CURL_IMAGE]),
    ]
    for image in (
        IMAGE,
        APP_IMAGE,
        STUB_IMAGE,
        POSTGRES_IMAGE,
        CURL_IMAGE,
    ):
        images += image_steps(engine, name, archive_dir, image)
    credentials = [
        Step(
            "create database reference",
            [
                *namespaced,
                "create",
                "secret",
                "generic",
                f"{PROJECT}-{key}",
                f"--from-literal=url=postgres://casecount_{role}@{DATABASE}",
            ],
        )
        for key, role in DATABASES.items()
    ]
    return [
        Step("start the cluster", cluster_command(engine, name, port)),
        Step(
            "read the kubeconfig",
            [engine, "exec", name, "cat", "/etc/rancher/k3s/k3s.yaml"],
            retries=60,
            write_to=kubeconfig,
            replace=("https://127.0.0.1:6443", f"https://127.0.0.1:{port}"),
        ),
        Step(
            "wait for the node",
            [*kubectl, "wait", "--for=condition=Ready", "node", "--all", "--timeout=10s"],
            retries=30,
        ),
        *images,
        Step("create the namespace", [*kubectl, "create", "namespace", NAMESPACE]),
        Step(
            "create the namespace of the dependencies",
            [*kubectl, "create", "namespace", BACKING_NAMESPACE],
        ),
        *credentials,
        Step("create test client secret", [*namespaced, "create", "secret", "generic",
             "casecount-oidc", "--from-file=clientSecret=/dev/stdin"]),
        Step(
            "create the ConfigMap with the database roles",
            [*backing, "create", "configmap", "postgres-roles",
             f"--from-file=roles.sql={ROLES_FILE}"],
        ),
        Step(
            "start the database",
            [*backing, "apply", "--filename", str(CHART / "ci" / "backing-fixture.yaml")],
        ),
        Step(
            "wait for the database",
            [*backing, "wait", "--for=condition=Ready", "pod/postgres",
             "--timeout=180s"],
        ),
    ]  # fmt: skip


# k3s can initially block even allowed pods. Give both sources the same retry window
# inside one pod. A later denial must never hide an earlier successful connection.
PROBE = """
for attempt in 1 2 3 4 5; do
    if [ "$1" = postgres ]; then
        getent hosts "$2" >/dev/null || exit 1
        pg_isready -q -t 2 -h "$2" -U postgres -d casecount
        code=$?
        case "$code" in 0) break ;; 2) ;; *) exit 1 ;; esac
    else
        connections=$(curl -fs --max-time 2 -H "Host: 127.0.0.1:8080" \
            -o /tmp/body -w '%{num_connects}' "$2")
        code=$?
        if [ "$code" = 0 ]; then
            cat /tmp/body || exit 1
            break
        fi
        [ "$connections" = 0 ] || exit 1
        case "$code" in 7|28) ;; *) exit 1 ;; esac
    fi
    sleep 1
done
if [ "$code" = 0 ]; then
    [ "$3" = allow ]
else
    [ "$3" = deny ] && echo blocked
fi
"""


def probe(
    kube: list[str], role: str, url: str, *, deny: bool = False, expected: str | None = None
) -> Step:
    database = url == DATABASE_HOST
    command = [
        *kube,
        "run",
        "probe",
        "--rm",
        "-i",
        "--restart=Never",
        f"--labels=role={role}",
        f"--image={POSTGRES_IMAGE if database else CURL_IMAGE}",
        "--image-pull-policy=Never",
        "--command",
        "--",
        "sh",
        "-c",
        PROBE,
        "probe",
        "postgres" if database else "http",
        url,
        "deny" if deny else "allow",
    ]
    return Step(
        f"check {role} access to {url} from {kube[-1]}",
        command,
        contains="blocked" if deny else expected,
    )


# k3s can reject the first connection from each new pod while it updates the
# backing namespace policy. A replacement Job pod gets a new IP and starts over.
DATABASE_WAIT = """
for attempt in 1 2 3 4 5; do
    PGCONNECT_TIMEOUT=2 psql -X -w -h "$1" -U "$2" -d casecount -c 'SELECT 1' && exit 0
    sleep 1
done
exit 1
"""


def stage_chart(directory: Path) -> None:
    chart = shutil.copytree(CHART, directory / PROJECT)
    containers = (CHART / "ci/stub-containers.yaml").read_text(encoding="utf-8")
    marker = "      containers:\n"
    for name, role in (("job-migrate", "migrate"), ("deployment-api", "app")):
        path = chart / f"templates/{name}.yaml"
        template = path.read_text(encoding="utf-8")
        if template.count(marker) != 1:
            raise ValueError(f"{path}: expected one pod container list")
        wait = f"""      initContainers:
        - name: wait-for-postgres
          image: {POSTGRES_IMAGE}
          imagePullPolicy: Never
          command: ["sh", "-c"]
          args:
            - |
{textwrap.indent(DATABASE_WAIT.strip(), " " * 14)}
            - wait
            - {DATABASE_HOST}
            - casecount_{role}
"""
        # Discovery needs the loopback issuer before Helm waits for readiness.
        extra = textwrap.indent(containers, " " * 8) if role == "app" else ""
        path.write_text(template.replace(marker, wait + marker + extra), encoding="utf-8")


def helm_steps(kubeconfig: str) -> list[Step]:
    flags = ["--kubeconfig", kubeconfig, "--namespace", NAMESPACE]
    kube = ["kubectl", *flags]
    outside = ["kubectl", "--kubeconfig", kubeconfig, "--namespace", "default"]
    api = f"http://{API}.{NAMESPACE}:8080/readyz"
    app = f"http://{APP}.{NAMESPACE}:8080/config.json"
    metrics = f"http://{API}.{NAMESPACE}:9090/metrics"
    test_pod = f"pod/{RELEASE}-test"
    result = [
        probe(kube, "client", DATABASE_HOST),
        probe(outside, "client", DATABASE_HOST, deny=True),
    ]
    for action, legal in [("install", "imprint"), ("upgrade", "updated")]:
        link = f"https://example.org/{legal}"
        result.extend(
            [
                Step(
                    action,
                    [
                        "helm",
                        action,
                        RELEASE,
                        str(Path(kubeconfig).parent / PROJECT),
                        *flags,
                        "--wait",
                        "--wait-for-jobs",
                        "--rollback-on-failure",
                        "-f",
                        str(CHART / "ci/install-values.yaml"),
                        "--set-string",
                        f"app.imprintUrl={link}",
                    ],
                ),
                *(
                    Step(
                        "wait for " + service,
                        [*kube, "rollout", "status", f"deployment/{service}", "--timeout=180s"],
                    )
                    for service in [API, APP]
                ),
                Step(
                    "remove any previous test result",
                    [*kube, "delete", test_pod, "--ignore-not-found"],
                ),
                Step("test services", ["helm", "test", RELEASE, *flags]),
                Step(
                    "verify the test pod succeeded",
                    [*kube, "get", test_pod, "-o", "jsonpath={.status.phase}"],
                    expect="Succeeded",
                ),
                probe(kube, "proxy", api),
                probe(outside, "proxy", api, deny=True),
                probe(kube, "unrelated", api, deny=True),
                probe(kube, "proxy", app, expected=link),
                probe(outside, "proxy", app, deny=True),
                probe(kube, "unrelated", app, deny=True),
                probe(kube, "metrics", metrics, expected="go_goroutines"),
                probe(outside, "metrics", metrics, deny=True),
                probe(kube, "proxy", metrics, deny=True),
                Step(
                    "sign in and request the current user",
                    [
                        *kube,
                        "exec",
                        f"deployment/{API}",
                        "-c",
                        "browser",
                        "--",
                        "sh",
                        "-ec",
                        "jar=$(mktemp); trap 'rm -f \"$jar\"' EXIT; "
                        'curl -sS -L -c "$jar" -o /dev/null http://127.0.0.1:8080/v1/auth/sign-in; '
                        'curl -fsS -b "$jar" http://127.0.0.1:8080/v1/me',
                    ],
                    contains="crew@example.org",
                ),
                Step(
                    "check the single business",
                    [
                        "kubectl",
                        "--kubeconfig",
                        kubeconfig,
                        "-n",
                        BACKING_NAMESPACE,
                        "exec",
                        "postgres",
                        "--",
                        "psql",
                        "-U",
                        "postgres",
                        "-d",
                        PROJECT,
                        "-Atc",
                        "select name from businesses",
                    ],
                    expect="Demo $(PATH) $$",
                ),
            ]
        )
    return result


def steps(engine: str, name: str, archive_dir: str, port: int, postgres: str) -> list[Step]:
    return setup_steps(engine, name, archive_dir, port, postgres) + helm_steps(
        str(Path(archive_dir) / "kubeconfig")
    )


def diagnose_commands(engine: str, name: str, archive_dir: str) -> list[list[str]]:
    """What a person needs after a failure: the pods, the events, the description of the pods and
    the logs of the API and of the migration. No command prints a Secret."""
    kubeconfig = str(Path(archive_dir) / "kubeconfig")
    kubectl = ["kubectl", "--kubeconfig", kubeconfig]
    mine = [*kubectl, "--namespace", NAMESPACE]
    return [
        [*kubectl, "get", "pods,networkpolicies", "--all-namespaces", "--output", "wide"],
        [*mine, "get", "events", "--sort-by", ".lastTimestamp"],
        [*mine, "logs", "--selector", "app.kubernetes.io/component=api", "--prefix",
         "--all-containers", "--ignore-errors", "--tail=50"],
        [*mine, "logs", "--selector", "app.kubernetes.io/component=migrate", "--prefix",
         "--all-containers", "--ignore-errors", "--tail=50"],
        [*mine, "describe", "pods"],
        ["helm", "history", RELEASE, "--kubeconfig", kubeconfig, "--namespace", NAMESPACE],
        [engine, "logs", "--tail", "40", name],
    ]  # fmt: skip


def run_step(
    step: Step,
    run: Runner,
    capture: Capture,
    write: Writer,
    pause: Callable[[float], None],
) -> bool:
    """Runs one step, again after a pause when it has retries. Returns whether it passed."""
    attempts = step.retries + 1
    ok = False
    for attempt in range(attempts):
        if attempt:
            pause(2)
        last = attempt == attempts - 1
        if step.write_to is not None:
            code, output = capture(step.command)
            ok = code == 0 and output != ""
            if ok:
                text = output
                if step.replace is not None:
                    text = text.replace(*step.replace)
                write(step.write_to, text)
        elif step.contains is not None:
            code, output = capture(step.command)
            ok = code == 0 and step.contains in output
            if not ok and last:
                print(f"chart_install: {step.contains!r} is not in the answer", file=sys.stderr)
        elif step.expect is None:
            ok = run(step.command) == 0
        else:
            code, output = capture(step.command)
            ok = code == 0 and output.strip() == step.expect
            if not ok and last:
                print(
                    f"chart_install: expected {step.expect!r}, got {output.strip()!r}",
                    file=sys.stderr,
                )
        if ok:
            break
    return ok


def run_install(
    engine: str,
    name: str,
    archive_dir: str,
    port: int,
    postgres: str,
    run: Runner,
    capture: Capture,
    write: Writer,
    pause: Callable[[float], None] = time.sleep,
) -> int:
    """Runs the plan and always deletes the cluster. Returns the exit code."""
    try:
        for step in steps(engine, name, archive_dir, port, postgres):
            if not run_step(step, run, capture, write, pause):
                print(f"chart_install: failed to {step.label}", file=sys.stderr)
                for diagnose in diagnose_commands(engine, name, archive_dir):
                    print("== diagnosis:", " ".join(diagnose), flush=True)
                    run(diagnose)
                return 1
        print("chart_install: the chart installed, upgraded and its tests passed")
        return 0
    finally:
        run([engine, "rm", "--force", "--volumes", name])


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print("usage: chart_install.py <compose command>", file=sys.stderr)
        return 2
    os.environ["CASECOUNT_OIDC_CLIENT_SECRET"] = secrets.token_urlsafe()
    compose = shlex.split(argv[1])
    try:
        postgres = subprocess.check_output(
            [*compose, "config", "--images", "db"], text=True
        ).strip()  # noqa: S603
    except OSError, subprocess.CalledProcessError:
        print("chart_install: could not read Compose images", file=sys.stderr)
        return 1
    engine = engine_of(argv[1])

    def run(command: Sequence[str], *, timeout: int | None = None) -> int:
        print("+", " ".join(command), flush=True)
        return subprocess.run(  # noqa: S603
            list(command),
            cwd=ROOT,
            check=False,
            timeout=timeout,
            input=secrets.token_bytes(32).hex().encode()
            if command[-1].endswith("=/dev/stdin")
            else None,
        ).returncode

    def capture(command: Sequence[str]) -> tuple[int, str]:
        result = subprocess.run(  # noqa: S603
            list(command), cwd=ROOT, check=False, capture_output=True, text=True
        )
        return result.returncode, result.stdout

    def write(path: str, text: str) -> None:
        Path(path).write_text(text, encoding="utf-8")

    build = [
        *compose,
        "--profile",
        "app",
        "build",
        "migrate",
        "app",
        "oidc-stub",
    ]
    try:
        build_status = run(build, timeout=10 * 60)
    except OSError:
        print("chart_install: could not start Compose build", file=sys.stderr)
        return 1
    except subprocess.TimeoutExpired:
        print("chart_install: Compose build timed out", file=sys.stderr)
        return 1
    if build_status:
        print("chart_install: failed to build images", file=sys.stderr)
        return 1

    with tempfile.TemporaryDirectory() as archive_dir:
        try:
            stage_chart(Path(archive_dir))
        except (OSError, ValueError) as error:
            print(f"chart_install: {error}", file=sys.stderr)
            return 1
        return run_install(
            engine,
            cluster_name(os.getpid()),
            archive_dir,
            free_port(),
            postgres,
            run,
            capture,
            write,
        )


if __name__ == "__main__":
    sys.exit(main(sys.argv))
