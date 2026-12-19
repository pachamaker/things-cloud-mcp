"""Check the fully resolved production image set without reading env files."""
import subprocess
import unittest


class DeploymentImages(unittest.TestCase):
    def test_pinned_indexes(self):
        images = subprocess.check_output(
            ["docker", "compose", "-f", "deploy/compose.vps.yaml", "config",
             "--no-env-resolution", "--images"], text=True
        ).splitlines()
        expected = {"caddy", "ghcr.io/pachamaker/things-cloud-mcp", "ghcr.io/pocket-id/pocket-id"}
        self.assertCountEqual([image.split(":")[0] for image in images], expected)
        for image in images:
            self.assertRegex(image, r"^[^:@]+:v?\d+\.\d+\.\d+[-.\w]*@sha256:[a-f0-9]{64}$")
