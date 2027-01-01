package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// takeOver closes an older Control Center that is running and puts this program in its place.
// It returns true when the new program was started from the old one's folder (this copy then ends).
func takeOver() (started bool) {
	self, _ := os.Executable()
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	target := ""
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		n := strings.ReplaceAll(lower(windows.UTF16ToString(e.ExeFile[:])), " ", "")
		if int(e.ProcessID) == os.Getpid() || !strings.HasPrefix(n, "controlcenter") {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, e.ProcessID)
		if err != nil {
			continue
		}
		buf := make([]uint16, 1024)
		size := uint32(len(buf))
		if windows.QueryFullProcessImageName(h, 0, &buf[0], &size) == nil {
			target = windows.UTF16ToString(buf[:size])
		}
		windows.TerminateProcess(h, 0) // only this program: the radio it may have started keeps playing
		windows.WaitForSingleObject(h, 5000)
		windows.CloseHandle(h)
	}
	if target == "" || strings.EqualFold(target, self) {
		return false
	}
	b, err := os.ReadFile(self)
	if err != nil || os.WriteFile(target+".new", b, 0o755) != nil {
		return false
	}
	os.Remove(target + ".old")
	if os.Rename(target, target+".old") != nil {
		os.Remove(target + ".new")
		return false
	}
	if os.Rename(target+".new", target) != nil {
		os.Rename(target+".old", target)
		return false
	}
	time.Sleep(300 * time.Millisecond)
	return startDetached(target, filepath.Dir(target)) == nil
}
