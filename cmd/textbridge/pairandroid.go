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
	// Bring Chrome up, then open the sign-in tab through DevTools so the
	// raw config page can be replaced before it is shown.
	adbShell("am start -n com.android.chrome/com.google.android.apps.chrome.Main")
	opened := false
	for i := 0; i < 20 && !opened; i++ {
		_ = exec.Command("adb", "forward", "tcp:"+androidPort, "localabstract:chrome_devtools_remote").Run()
		opened = openSigninTab(androidPort) == nil
		if !opened {
			time.Sleep(500 * time.Millisecond)
		}
	}
	if !opened {
		adbShell("am start -a android.intent.action.VIEW -p com.android.chrome -d '" + signinURL + "'")
	}
	fmt.Println("Step 1 of 2: Sign in")
	fmt.Println("  Chrome is opening. Sign in with the Google account your Messages app uses,")
	fmt.Println("  or tap it if it's listed. You'll come right back here.")
	fmt.Println()
	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		time.Sleep(300 * time.Millisecond)
		if !opened {
			// Re-forwarding would drop the open DevTools connection.
			_ = exec.Command("adb", "forward", "tcp:"+androidPort, "localabstract:chrome_devtools_remote").Run()
		}
		watchConfigTab(androidPort)
		if ok, err := saveIfSignedIn(androidPort); ok || err != nil {
			if ok {
				fmt.Println("  Signed in.")
				fmt.Println()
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
