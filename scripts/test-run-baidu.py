"""离线检查生产启动器的参数，不读取 .env、不启动容器、不访问百度。"""

import runpy
import sys
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import Mock, patch


class BaiduLauncherTests(unittest.TestCase):
    def launch(self, *args, token="fixture-only"):
        account = SimpleNamespace(pw_uid=1001, pw_gid=1001)
        with patch.dict(sys.modules, {"pwd": SimpleNamespace(getpwnam=lambda _: account)}):
            main = runpy.run_path(str(Path(__file__).parent / "seo" / "run-baidu"))["main"]
        read = Mock(return_value=token)
        with (patch.dict(main.__globals__, read_token=read),
              patch.object(sys, "argv", ["run-baidu", *args]),
              patch("subprocess.check_output", return_value="image-id"),
              patch("subprocess.run", return_value=SimpleNamespace(returncode=0)) as docker,
              self.assertRaises(SystemExit) as result):
            main()
        self.assertEqual(result.exception.code, 0)
        command = docker.call_args.args[0]
        options = command[command.index("sh") + 1:]
        self.assertEqual(options[options.index("--api") + 1], "http://data.zz.baidu.com/urls")
        self.assertEqual(options[options.index("--state") + 1], "/state/baidu.json")
        if "--dry-run" in args:
            read.assert_not_called()
            token = ""
        self.assertEqual(docker.call_args.kwargs["input"], token + "\n")
        self.assertNotIn("fixture-only", " ".join(command))
        return options

    def test_scheduled_and_home(self):
        normal = self.launch()
        self.assertEqual(normal[-6:], ["--limit", "10", "--batch-size", "5", "--retries", "2"])
        verify = self.launch("--verify-home")
        self.assertEqual(verify[-8:], ["--url", "/", "--limit", "1", "--batch-size", "1", "--retries", "0"])

    def test_preview_never_sends_token(self):
        self.assertIn("--dry-run", self.launch("--dry-run"))
        self.assertIn("--dry-run", self.launch(token=""))


if __name__ == "__main__":
    unittest.main()
