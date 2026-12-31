package desktop

import "os/exec"

// PlaySound starts a desktop alert without blocking the GTK loop.
func PlaySound() {
	go func() {
		if err := exec.Command("canberra-gtk-play", "-i", "message-new-instant", "-d", "时记提醒").Run(); err != nil {
			_ = exec.Command("paplay", "/usr/share/sounds/freedesktop/stereo/message.oga").Run()
		}
	}()
}
