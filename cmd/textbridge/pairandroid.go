package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const androidPort = "9222"

// androidCookies signs in through the phone's own Chrome. It reaches Chrome's
// DevTools socket over Wireless debugging (adb to this same phone), opens the
// Google Messages sign-in page, and waits until the user is signed in.
func androidCookies() error {
	if _, err := exec.LookPath("adb"); err != nil {
		return errors.New("adb not found; run: pkg install android-tools")
	}
	if err := adbConnect(); err != nil {
		return err
	}
	if !strings.Contains(adbShell("cat /proc/net/unix"), "chrome_devtools_remote") {
		// Chrome only opens its DevTools socket while ADB debugging is on.
		adbShell("settings put global adb_enabled 1")
		adbShell("am force-stop com.android.chrome")
	}
	url := "https://accounts.google.com/AccountChooser?continue=https://messages.google.com/web/config"
	adbShell("am start -a android.intent.action.VIEW -p com.android.chrome -d '" + url + "'")
	fmt.Println("Chrome opened. Sign in to the Google account your Messages app uses")
	fmt.Println("(if you are already signed in, just wait). Then come back here.")
	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		time.Sleep(time.Second)
		_ = exec.Command("adb", "forward", "tcp:"+androidPort, "localabstract:chrome_devtools_remote").Run()
		if ok, err := saveIfSignedIn(androidPort); ok || err != nil {
			if ok {
				closeConfigTabs(androidPort)
				fmt.Println("Signed in.")
				_ = exec.Command("am", "start", "-n", "com.termux/.app.TermuxActivity").Run()
			}
			return err
		}
	}
	return errors.New("timed out waiting for sign-in")
}

func adbShell(cmd string) string {
	out, _ := exec.Command("adb", "shell", cmd).CombinedOutput()
	return string(out)
}

func adbReady() bool {
	out, _ := exec.Command("adb", "devices").Output()
	for _, line := range strings.Split(string(out), "\n")[1:] {
		if strings.HasSuffix(strings.TrimSpace(line), "\tdevice") || strings.HasSuffix(strings.TrimSpace(line), " device") {
			return true
		}
	}
	return false
}

// adbConnect finds this phone's Wireless debugging port (it changes after a
// reboot or Wi-Fi change) and connects adb to it.
func adbConnect() error {
	if adbReady() {
		return nil
	}
	fmt.Println("Looking for Wireless debugging...")
	var mu sync.Mutex
	var open []int
	sem := make(chan struct{}, 512)
	var wg sync.WaitGroup
	for p := 30000; p <= 65535; p++ {
		wg.Add(1)
		sem <- struct{}{}
		go func(p int) {
			defer wg.Done()
			defer func() { <-sem }()
			c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p), 300*time.Millisecond)
			if err == nil {
				c.Close()
				mu.Lock()
				open = append(open, p)
				mu.Unlock()
			}
		}(p)
	}
	wg.Wait()
	for _, p := range open {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		_ = exec.CommandContext(ctx, "adb", "connect", fmt.Sprintf("127.0.0.1:%d", p)).Run()
		cancel()
		if adbReady() {
			return nil
		}
		_ = exec.Command("adb", "disconnect", fmt.Sprintf("127.0.0.1:%d", p)).Run()
	}
	return errors.New("could not reach Wireless debugging. Turn it on in Developer options. " +
		"First time only: tap 'Pair device with pairing code' and run: adb pair 127.0.0.1:PORT CODE")
}
