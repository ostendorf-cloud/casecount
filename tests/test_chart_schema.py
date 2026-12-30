# SPDX-License-Identifier: Elastic-2.0
"""Invalid settings must fail before an install creates any resources."""

import json
import subprocess
import unittest
from pathlib import Path

CHART = Path(__file__).resolve().parents[1] / "charts" / "casecount"


class Values(unittest.TestCase):
    def test_invalid_inputs(self):
        for settings in (
            [
                {"publicUrl": origin}
                for origin in [
                    "",
                    "http://example.org",
                    "https://user@example.org",
                    "https://example.org/path",
                    "https://example.org:70000",
                    "https://example.org:443",
                    "http://127.0.0.1:80",
                    "http://localhost:80",
                ]
            ]
            + [
                {"api": {key: ""}}
                for key in [
                    "oidcIssuer",
                    "oidcClientId",
                    "databaseUrlSecretName",
                    "accountsDatabaseUrlSecretName",
                    "oidcClientSecretName",
                    "oidcClientSecretKey",
                ]
            ]
            + [
                {"api": {"oidcIssuer": "http://127.0.0.1:8081"}},
                {"api": {"allowedEmails": []}},
                {"migrate": {"ownerEmail": "invalid"}},
                {"migrate": {"ownerEmail": "crew@local"}},
                {"api": {"databaseUrlSecretName": "casecount-database-owner"}},
                {"api": {"servicePort": 9090}},
                {"api": {"imageDigest": "sha256:abc"}},
                {"api": {"shutdownTimeoutSeconds": 30}},
                {"api": {"databaseUrl": "inline"}},
                {"api": {"oidcClientSecret": "inline"}},
                {"api": {"httpRouteEnabled": True}},
                {"app": {"privacyUrl": "javascript:alert(1)"}},
                {"app": {"extraEnv": []}},
                {"migrate": {"databaseUrlSecretName": ""}},
                {"migrate": {"databaseUrlSecretKey": "..bad"}},
                {"migrate": {"databaseUrlSecretKey": "."}},
                {"api": {"databaseUrlSecretKey": "."}},
                {"api": {"accountsDatabaseUrlSecretKey": "."}},
                {"api": {"oidcClientSecretKey": "."}},
                {"migrate": {"businessName": "  "}},
            ]
        ):
            with self.subTest(settings=settings):
                rendered = subprocess.run(
                    ["helm", "template", "test", ".", "-f", "ci/minimal-values.yaml", "-f", "-"],
                    cwd=CHART,
                    input=json.dumps(settings),
                    text=True,
                    capture_output=True,
                )
                self.assertNotEqual(rendered.returncode, 0)
                self.assertIn("Error", rendered.stderr)
