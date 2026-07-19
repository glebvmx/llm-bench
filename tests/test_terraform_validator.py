"""Terraform validator unit + diagnostic tests."""

from __future__ import annotations

import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from benchmark.validators.process import have_cmd
from benchmark.validators.registry import run_validator
from benchmark.validators.terraform import (
    classify_init_error,
    extract_providers,
    plugin_cache_dir,
)


class ClassifyTests(unittest.TestCase):
    def test_dns_timeout(self) -> None:
        out = (
            "Error: Failed to query available provider packages\n"
            "Could not retrieve the list of available versions for provider hashicorp/aws:\n"
            "dial tcp: lookup registry.terraform.io on 192.168.100.1:53: "
            "read udp 192.168.100.5:36486->192.168.100.1:53: i/o timeout\n"
        )
        code, reason, transient = classify_init_error(out)
        self.assertEqual(code, "dns_resolve_failed")
        self.assertTrue(transient)
        self.assertIn("lookup", reason.lower())

    def test_tls(self) -> None:
        code, _, transient = classify_init_error("TLS handshake timeout with registry")
        self.assertEqual(code, "tls_handshake_failed")
        self.assertTrue(transient)

    def test_403(self) -> None:
        code, _, transient = classify_init_error(
            "status code 403 Forbidden from registry"
        )
        self.assertEqual(code, "http_403")
        self.assertFalse(transient)

    def test_404(self) -> None:
        code, _, transient = classify_init_error("Unexpected status code 404 Not Found")
        self.assertEqual(code, "http_404")
        self.assertFalse(transient)

    def test_provider_not_found(self) -> None:
        out = (
            "Error: Failed to query available provider packages\n"
            "Could not retrieve the list of available versions for provider hashicorp/nope:\n"
            "provider registry.terraform.io does not have a provider named hashicorp/nope\n"
        )
        code, _, transient = classify_init_error(out)
        self.assertEqual(code, "provider_not_found")
        self.assertFalse(transient)

    def test_permission(self) -> None:
        code, _, transient = classify_init_error("open /.terraform: permission denied")
        self.assertEqual(code, "permission_denied")
        self.assertFalse(transient)

    def test_proxy(self) -> None:
        code, _, transient = classify_init_error("proxyconnect tcp: proxy error")
        self.assertEqual(code, "proxy_error")
        self.assertTrue(transient)

    def test_timeout_flag(self) -> None:
        code, _, transient = classify_init_error(
            "timeout running: terraform init", timed_out=True
        )
        self.assertEqual(code, "timeout")
        self.assertTrue(transient)


class ProviderExtractTests(unittest.TestCase):
    def test_extract(self) -> None:
        code = 'source = "hashicorp/aws"\nsource = "hashicorp/null"'
        self.assertEqual(extract_providers(code), ["hashicorp/aws", "hashicorp/null"])


class PluginCacheTests(unittest.TestCase):
    def test_creates_default_cache(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            with patch.dict(
                os.environ, {"TF_PLUGIN_CACHE_DIR": str(Path(tmp) / "cache")}
            ):
                p = plugin_cache_dir()
                self.assertTrue(p.is_dir())
                self.assertEqual(p, Path(tmp) / "cache")


@unittest.skipUnless(have_cmd("terraform"), "terraform not installed")
class TerraformLiveTests(unittest.TestCase):
    """Live terraform — uses shared plugin cache; may hit network once."""

    @classmethod
    def setUpClass(cls) -> None:
        # Ensure cache dir exists so subsequent inits reuse providers
        plugin_cache_dir()

    def test_successful_null_resource(self) -> None:
        r = run_validator(
            "terraform",
            """```hcl
terraform {
  required_providers {
    null = { source = "hashicorp/null" }
  }
}
resource "null_resource" "x" {
  triggers = { a = "b" }
}
```""",
        )
        self.assertEqual(r.status, "PASS", r.log)
        self.assertIn("Status: PASS", r.log)
        self.assertIn("### Init", r.log)
        self.assertIn("### Fmt", r.log)
        self.assertIn("### Validate", r.log)
        self.assertIn("TF_PLUGIN_CACHE_DIR:", r.log)
        self.assertIn("Exit code: 0", r.log)
        self.assertEqual(r.details.get("semantic_validation"), "PASS")

    def test_second_run_uses_cache(self) -> None:
        code = """```hcl
terraform {
  required_providers {
    null = { source = "hashicorp/null" }
  }
}
resource "null_resource" "y" {
  triggers = { b = "c" }
}
```"""
        r1 = run_validator("terraform", code)
        r2 = run_validator("terraform", code)
        self.assertEqual(r1.status, "PASS", r1.log)
        self.assertEqual(r2.status, "PASS", r2.log)
        # Second should mention reusing / previously-installed or still PASS fast
        self.assertIn("Init", r2.log)

    def test_bad_provider_source_fails(self) -> None:
        r = run_validator(
            "terraform",
            """```hcl
terraform {
  required_providers {
    nope = { source = "hashicorp/this-provider-does-not-exist-xyz" }
  }
}
provider "nope" {}
```""",
        )
        self.assertEqual(r.status, "FAIL", r.log)
        self.assertIn("Reason code:", r.log)
        # Must NOT collapse to vague "network failure"
        self.assertNotIn("network failure → N/A", r.log)
        self.assertNotIn("network/provider download failed", r.log)

    def test_fake_aws_resource_fails_validate(self) -> None:
        r = run_validator(
            "terraform",
            """```hcl
terraform {
  required_providers {
    aws = { source = "hashicorp/aws" }
  }
}
provider "aws" { region = "us-east-1" }
resource "aws_totally_fake_resource" "x" {
  name = "y"
}
```""",
        )
        self.assertEqual(r.status, "FAIL", r.log)
        self.assertIn("### Validate", r.log)
        self.assertIn("Status: FAIL", r.log)

    def test_unsupported_argument_fails_validate(self) -> None:
        r = run_validator(
            "terraform",
            """```hcl
terraform {
  required_providers {
    null = { source = "hashicorp/null" }
  }
}
resource "null_resource" "x" {
  totally_fake_argument = true
}
```""",
        )
        self.assertEqual(r.status, "FAIL", r.log)
        self.assertIn("Validate", r.log)

    def test_unformatted_warns_but_can_pass(self) -> None:
        r = run_validator(
            "terraform",
            """```hcl
terraform {
  required_providers {
    null = { source = "hashicorp/null" }
  }
}
resource "null_resource" "x" {
triggers = { a = "b" }
}
```""",
        )
        self.assertIn(r.status, {"PASS", "N/A"}, r.log)
        if r.status == "PASS":
            self.assertTrue(
                any("fmt" in w.lower() for w in r.warnings) or "Status: WARN" in r.log,
                r.log,
            )

    def test_structured_log_has_stdout_stderr(self) -> None:
        r = run_validator(
            "terraform",
            """```hcl
terraform {
  required_providers {
    null = { source = "hashicorp/null" }
  }
}
resource "null_resource" "x" {}
```""",
        )
        self.assertIn("stdout:", r.log)
        self.assertIn("stderr:", r.log)
        self.assertIn("Duration:", r.log)


class TerraformMissingBinaryTests(unittest.TestCase):
    def test_missing_binary_raises(self) -> None:
        from benchmark.core.toolchain import ToolchainError

        with patch("benchmark.validators.terraform.have_cmd", return_value=False):
            with self.assertRaises(ToolchainError) as ctx:
                run_validator(
                    "terraform",
                    '```hcl\nresource "null_resource" "x" {}\n```',
                )
        self.assertIn("terraform", str(ctx.exception))


class TerraformNetworkClassifyIntegration(unittest.TestCase):
    def test_simulated_dns_becomes_na_not_vague(self) -> None:
        """Init retries exhausted on DNS → N/A with real reason code, never PASS."""
        dns_err = (
            "Error: Failed to query available provider packages\n"
            "dial tcp: lookup registry.terraform.io on 192.168.100.1:53: "
            "read udp 192.168.100.5:1->192.168.100.1:53: i/o timeout\n"
        )

        class FakeCmd:
            def __init__(self) -> None:
                self.exit_code = 1
                self.stdout = ""
                self.stderr = dns_err
                self.duration_sec = 1.0
                self.timed_out = False
                self.combined = dns_err

        with (
            patch("benchmark.validators.terraform.have_cmd", return_value=True),
            patch(
                "benchmark.validators.terraform.run_cmd_detailed",
                return_value=FakeCmd(),
            ),
            patch("benchmark.validators.terraform.time.sleep"),
        ):
            r = run_validator(
                "terraform",
                """```hcl
terraform {
  required_providers {
    aws = { source = "hashicorp/aws" }
  }
}
```""",
            )
        self.assertEqual(r.status, "N/A", r.log)
        self.assertIn("dns_resolve_failed", r.log)
        self.assertIn("Semantic validation", "\n".join(r.warnings) + r.log)
        self.assertNotIn("network failure → N/A", r.log)
        self.assertIn("Status: N/A", r.log)


if __name__ == "__main__":
    unittest.main()
