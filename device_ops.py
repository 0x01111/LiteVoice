"""LiteVoice lifecycle operations. The device transport is provided by xiaoya-ai."""
from pathlib import Path
import shutil
import subprocess
import time

HERE = Path(__file__).resolve().parent
BINARY = HERE / "xya-ai"
ROOT = "/userdata/xya-ai"
HOOK = "/data/cfg/rockchip_test/auto_reboot.sh"
ACTIONS = ("doctor", "install", "upgrade", "rollback", "uninstall", "verify")
OWNER = ('p=$(pidof OrionOSClient); test -n "$p" && '
         'grep -q "owner_pid *: $p$" /proc/asound/card0/pcm0c/sub0/status '
         '&& grep -q RUNNING /proc/asound/card0/pcm0c/sub0/status')


class Device:
    def __init__(self, run, upload):
        self.run = run
        self.upload = upload

    def checked(self, cmd, reason, inside=True):
        prefix = f'cd {ROOT} && test ! -L {ROOT} || exit 1; ' if inside else ''
        output = self.run(prefix + '( ' + cmd + ' ) && echo LV_OK')
        if output.splitlines()[-1:] != ['LV_OK']:
            raise RuntimeError(reason)
        return output[:-5].strip()

    def doctor(self, size=0):
        checks = {
            "数据目录权限": "test -w /userdata && test -w /tmp",
            "原厂日志": "test -r /userdata/user.log",
            "守护脚本": "pidof watch_orion_service.sh >/dev/null",
            "原厂麦克风": OWNER,
            "无线网络": "ip -4 addr show wlan0 | grep -q 'inet '",
        }
        for tool in "arecord aplay amixer setsid nohup sha256sum head stty readlink pidof".split():
            checks[tool] = f"command -v {tool} >/dev/null"
        commands = [f"({cmd}) || echo 'FAIL {name}'" for name, cmd in checks.items()]
        commands += ["df -k /userdata | tail -1 | awk '{print \"FREE\", $4}'",
                     f"if test -e {ROOT}; then echo EXISTING; else echo FRESH; fi",
                     f"test -f {HOOK} && test ! -L {HOOK} && command -v flock >/dev/null || echo NO_AUTOSTART"]
        report = self.checked("\n".join(commands) + "\n:", "诊断未完成", False)
        print("Go", "已安装" if shutil.which("go") else "未安装，构建需 Go 1.23+")
        print(report)
        free = next((int(x[5:]) for x in report.splitlines()
                     if x.startswith("FREE ") and x[5:].isdigit()), 0)
        if "FAIL " in report or not free:
            raise RuntimeError("设备检查未通过，请在原厂语音空闲时复查")
        if size and free * 1024 < size + 1024 * 1024:
            raise RuntimeError("可用空间不足以暂存程序并预留 1 MiB")
        print("DEVICE_CHECK_OK")
        return "EXISTING" in report

    def stop(self):
        self.checked('for p in $(pidof assistant); do '
                     'if [ "$(readlink /proc/$p/exe)" = "$PWD/assistant" ]; then '
                     'kill -TERM "$p" || exit 1; fi; done; '
                     'i=0; while pidof assistant >/dev/null; do '
                     'i=$((i+1)); test "$i" -lt 15 || exit 1; sleep 1; done',
                     "助手未停止或存在其他同名进程")

    def verify(self):
        self.checked('p=$(pidof assistant); test -n "$p" && '
                     'test "$(readlink /proc/$p/exe)" = "$PWD/assistant" && '
                     'grep -q "^READY voice" status.log', "助手尚未就绪")
        print("READY voice")

    def start(self):
        self.checked('test -s key && test -x assistant && ! pidof assistant >/dev/null || exit 1; '
                     'umask 077; : >status.log || exit 1; '
                     'nohup setsid ./assistant listen </dev/null >>status.log 2>&1 & '
                     'i=0; while ! grep -q "^READY voice" status.log; do '
                     'sleep 1; i=$((i+1)); test "$i" -lt 35 && pidof assistant >/dev/null || exit 1; done',
                     "启动失败，请检查网络和密钥")
        self.verify()

    def install(self):
        if not BINARY.is_file():
            raise RuntimeError("请先运行 ./build.sh")
        if self.doctor(BINARY.stat().st_size):
            raise RuntimeError("已有安装目录，拒绝覆盖。升级请使用 upgrade")
        self.checked(f"umask 077; mkdir {ROOT}", "创建目录失败", False)
        try:
            self.upload("assistant", BINARY.read_bytes())
            self.checked("./assistant check && ./assistant probe", "设备或 HTTPS 检查失败")
        except BaseException:
            self.archive()
            raise
        print("INSTALL_OK")

    def archive(self):
        name = f"{ROOT}.backup-{time.time_ns()}"
        self.checked(f'test ! -e {name} && test ! -L {ROOT} && mv {ROOT} {name}',
                     "备份未完成，请检查设备目录", False)
        print("BACKUP", name)

    def switch(self, upgrade):
        if upgrade and not BINARY.is_file():
            raise RuntimeError("请先运行 ./build.sh")
        self.doctor(BINARY.stat().st_size if upgrade else 0)
        self.checked('test -x assistant && test ! -L assistant && test -s key && test ! -e assistant.switch && test ! -L assistant.switch',
                     "缺少原程序、密钥或上次切换未完成")
        if upgrade:
            self.upload("assistant.next", BINARY.read_bytes())
            candidate = "assistant.next"
        else:
            candidate = "assistant.previous"
        self.checked(f'test -f {candidate} && test ! -L {candidate} && chmod 700 {candidate} && ./{candidate} probe',
                     "候选程序或网络检查失败，未停止现有助手")
        running = self.run("pidof assistant >/dev/null && echo YES || echo NO") == "YES"
        self.stop()
        # Hard link preserves the original inode across an atomic replacement.
        try:
            self.checked(f'ln assistant assistant.switch && (mv {candidate} assistant || {{ rm -f assistant.switch; exit 1; }})',
                         "切换失败，请检查文件系统")
            self.start()
        except (RuntimeError, subprocess.SubprocessError):
            self.stop()
            self.checked("if test -f assistant.switch; then mv -f assistant.switch assistant; fi",
                         "自动恢复失败，保留 assistant.switch 供恢复")
            if running:
                self.start()
            raise RuntimeError("切换未成功，已恢复原程序")
        self.checked("mv -f assistant.switch assistant.previous && sync", "保留回滚版本失败")
        print("UPGRADE_OK" if upgrade else "ROLLBACK_OK")

    def uninstall(self):
        self.checked('test -x assistant && rm -f autostart', "无法停用开机启动")
        self.stop()
        # Only revert the hook when its contents still match our original + exact addition.
        self.checked(f'''hook={HOOK}
if test -f "$hook" && grep -q '^# xya-ai start$' "$hook"; then
  test ! -L "$hook" && test -f original-boot.sh && test -f installed-boot.sha || exit 1
  actual=$(sha256sum original-boot.sh "$hook") || exit 1
  test "$actual" = "$(cat installed-boot.sha)" || exit 1
  tmp="$hook.restore.$$"
  sh -n original-boot.sh && cp -p original-boot.sh "$tmp" && mv "$tmp" "$hook" || exit 1
fi''', "已停用助手，启动脚本缺少校验记录或有外部改动，保留原状供人工核对")
        self.checked(OWNER, "原厂麦克风尚未恢复，保留目录", False)
        self.archive()
        print("UNINSTALL_OK")


def dispatch(action, run, upload):
    device = Device(run, upload)
    try:
        if action in ("upgrade", "rollback"):
            device.switch(action == "upgrade")
        else:
            getattr(device, action)()
    except (RuntimeError, subprocess.SubprocessError) as exc:
        raise SystemExit(str(exc)) from None
