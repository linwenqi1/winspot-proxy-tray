//go:build windows

package supervisor

import (
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const cliSingletonMutexName = `Global\winspot-proxy-cli-singleton`

var (
	kernel32                  = windows.NewLazySystemDLL("kernel32.dll")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	procAttachConsole         = kernel32.NewProc("AttachConsole")
	procFreeConsole           = kernel32.NewProc("FreeConsole")
	procSetConsoleCtrlHandler = kernel32.NewProc("SetConsoleCtrlHandler")

	consoleMu sync.Mutex
)

// IsAdmin reports whether the current process token belongs to the local Administrators group.
func IsAdmin() (bool, error) {
	var sid *windows.SID
	err := windows.AllocateAndInitializeSid(
		&windows.SECURITY_NT_AUTHORITY,
		2,
		windows.SECURITY_BUILTIN_DOMAIN_RID,
		windows.DOMAIN_ALIAS_RID_ADMINS,
		0, 0, 0, 0, 0, 0,
		&sid,
	)
	if err != nil {
		return false, err
	}
	defer windows.FreeSid(sid)

	return windows.Token(0).IsMember(sid)
}

// IsCLIRunning probes whether another standalone hotspot-cli.exe holds its kernel singleton mutex.
func IsCLIRunning() bool {
	namePtr, err := windows.UTF16PtrFromString(cliSingletonMutexName)
	if err != nil {
		return false
	}
	h, err := windows.OpenMutex(windows.SYNCHRONIZE, false, namePtr)
	if err == nil {
		_ = windows.CloseHandle(h)
		return true
	}
	return errors.Is(err, windows.ERROR_ACCESS_DENIED)
}

// hasAttachedConsole reports whether the current process is attached to any console,
// including headless/ConPTY consoles (e.g. GitHub Actions) where GetConsoleWindow() is 0.
func hasAttachedConsole() bool {
	var pid uint32
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&pid)), 1)
	return n > 0
}

// configureHiddenProcess sets Windows process creation flags so hotspot-cli.exe
// never flashes a console window while still being able to receive CTRL_BREAK_EVENT.
// Returns ownConsole=true when the child was given its own hidden console.
func configureHiddenProcess(cmd *exec.Cmd) (ownConsole bool) {
	flags := uint32(windows.CREATE_NEW_PROCESS_GROUP)
	if !hasAttachedConsole() {
		// Windows subsystem app (no parent console): create a dedicated hidden console
		// so AttachConsole + GenerateConsoleCtrlEvent(CTRL_BREAK_EVENT) works reliably.
		flags |= windows.CREATE_NEW_CONSOLE
		ownConsole = true
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: flags,
	}
	return ownConsole
}

// sendGracefulStop delivers CTRL_BREAK_EVENT to the child process group so Go's
// os/signal handler in hotspot-cli.exe triggers os.Interrupt and runs clean shutdown.
func sendGracefulStop(pid uint32, ownConsole bool) error {
	consoleMu.Lock()
	defer consoleMu.Unlock()

	if ownConsole {
		r1, _, attachErr := procAttachConsole.Call(uintptr(pid))
		if r1 == 0 {
			return fmt.Errorf("AttachConsole(%d) 失败: %w", pid, attachErr)
		}
		defer func() {
			_, _, _ = procFreeConsole.Call()
		}()
	}

	// Shield our own tray process from reacting to the control event we emit.
	_, _, _ = procSetConsoleCtrlHandler.Call(0, 1)
	defer func() {
		// Brief delay before restoring handler so the async ctrl event completes safely.
		time.Sleep(25 * time.Millisecond)
		_, _, _ = procSetConsoleCtrlHandler.Call(0, 0)
	}()

	if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, pid); err != nil {
		return fmt.Errorf("GenerateConsoleCtrlEvent(CTRL_BREAK_EVENT, %d) 失败: %w", pid, err)
	}
	return nil
}

// jobGuard owns a Windows Job Object configured with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
// so hotspot-cli.exe can never outlive a crashed or force-terminated tray process.
type jobGuard struct {
	handle windows.Handle
}

func newKillOnCloseJob() (*jobGuard, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("CreateJobObject 失败: %w", err)
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE

	_, err = windows.SetInformationJobObject(
		h,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, fmt.Errorf("SetInformationJobObject 失败: %w", err)
	}
	return &jobGuard{handle: h}, nil
}

func (j *jobGuard) AssignPID(pid int) error {
	if j == nil || j.handle == 0 {
		return nil
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("OpenProcess(%d) 失败: %w", pid, err)
	}
	defer windows.CloseHandle(proc)

	if err := windows.AssignProcessToJobObject(j.handle, proc); err != nil {
		return fmt.Errorf("AssignProcessToJobObject(%d) 失败: %w", pid, err)
	}
	return nil
}

func (j *jobGuard) Close() {
	if j == nil || j.handle == 0 {
		return
	}
	_ = windows.CloseHandle(j.handle)
	j.handle = 0
}
