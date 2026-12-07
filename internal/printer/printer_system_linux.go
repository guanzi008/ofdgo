//go:build !android

package printer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const cupsQueue = "OFDGo-Virtual-Printer"

var cupsQueueMu sync.Mutex

type cupsClient struct {
	socket string
	stat   string
	admin  string
}

func localCUPS() (cupsClient, error) {
	client := cupsClient{stat: "/usr/bin/lpstat", admin: "/usr/sbin/lpadmin"}
	for _, path := range []string{client.stat, client.admin} {
		if _, err := os.Stat(path); err != nil {
			return client, errors.New("请安装 CUPS 打印服务和客户端")
		}
	}
	for _, path := range []string{"/run/cups/cups.sock", "/var/run/cups/cups.sock"} {
		if info, err := os.Stat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
			client.socket = path
			return client, nil
		}
	}
	return client, errors.New("本机 CUPS 打印服务未运行")
}

func cupsCommand(timeout time.Duration, program string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return "", errors.New("等待 CUPS 操作超时，请检查打印服务")
	}
	return strings.TrimSpace(string(output)), err
}

func (client cupsClient) queue() (uri string, err error) {
	output, err := cupsCommand(4*time.Second, client.stat, "-h", client.socket, "-v")
	if err != nil {
		if output == "lpstat: No destinations added." {
			return "", nil
		}
		return "", cupsError("无法查询本机 CUPS 队列", output, err)
	}
	for _, line := range strings.Split(output, "\n") {
		name, device, found := strings.Cut(line, ": ")
		if found && strings.EqualFold(name, "device for "+cupsQueue) {
			return strings.TrimSpace(device), nil
		}
	}
	return "", nil
}

func (client cupsClient) checkQueueOwner(uri string) error {
	if uri == "" {
		return nil
	}
	output, err := cupsCommand(4*time.Second, client.stat, "-h", client.socket, "-l", "-p", cupsQueue)
	if err != nil {
		return cupsError("无法查询虚拟打印机", output, err)
	}
	for _, line := range strings.Split(output, "\n") {
		if strings.TrimSpace(line) == "Description: "+DefaultName {
			return nil
		}
	}
	return fmt.Errorf("本机已有名为 %s 的其他打印队列", cupsQueue)
}

func QuerySystemPrinter(targetURL string) SystemStatus {
	status := SystemStatus{Supported: true}
	client, err := localCUPS()
	if err != nil {
		status.Error = err.Error()
		return status
	}
	uri, err := client.queue()
	if err == nil {
		err = client.checkQueueOwner(uri)
	}
	if err != nil {
		status.Error = err.Error()
		return status
	}
	status.Available = true
	status.Installed = uri != ""
	status.Complete = status.Installed && normalizeSystemIPPURL(uri) == normalizeSystemIPPURL(targetURL)
	return status
}

func InstallSystemPrinter(targetURL string) error {
	uri, err := validateSystemIPPURL(targetURL)
	if err != nil {
		return err
	}
	uri = strings.Replace(uri, "http://", "ipp://", 1)
	return changeCUPSQueue("-p", cupsQueue, "-v", uri, "-m", "everywhere", "-D", DefaultName,
		"-o", "printer-is-shared=false", "-o", "printer-error-policy=abort-job", "-E")
}

func UninstallSystemPrinter() error {
	return changeCUPSQueue("-x", cupsQueue)
}

func changeCUPSQueue(args ...string) error {
	cupsQueueMu.Lock()
	defer cupsQueueMu.Unlock()
	client, err := localCUPS()
	if err != nil {
		return err
	}
	uri, err := client.queue()
	if err != nil {
		return err
	}
	if err := client.checkQueueOwner(uri); err != nil {
		return err
	}
	if args[0] == "-x" && uri == "" {
		return nil
	}
	args = append([]string{"-h", client.socket}, args...)
	output, err := cupsCommand(20*time.Second, client.admin, args...)
	if err == nil {
		return nil
	}
	message := strings.ToLower(output)
	for _, marker := range []string{"forbidden", "unauthorized", "not authorized", "authentication", "password", "permission denied"} {
		if !strings.Contains(message, marker) {
			continue
		}
		const pkexec = "/usr/bin/pkexec"
		if _, statErr := os.Stat(pkexec); statErr != nil {
			return errors.New("CUPS 需要管理员授权，请安装 pkexec 或在系统打印设置中操作")
		}
		output, err = cupsCommand(2*time.Minute, pkexec, append([]string{client.admin}, args...)...)
		if err == nil {
			return nil
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 126 {
			return errors.New("已取消管理员授权")
		}
		break
	}
	return cupsError("设置本机 CUPS 队列失败", output, err)
}

func cupsError(message, output string, err error) error {
	if output == "" {
		return fmt.Errorf("%s：%w", message, err)
	}
	return fmt.Errorf("%s：%s", message, output)
}
