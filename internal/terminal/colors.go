package terminal

import (
	"fmt"
	"time"
)

const (
	ColorReset   = "\033[0m"
	ColorBlack   = "\033[30m"
	ColorRed     = "\033[31m"
	ColorGreen   = "\033[32m"
	ColorYellow  = "\033[33m"
	ColorBlue    = "\033[34m"
	ColorPurple  = "\033[35m"
	ColorCyan    = "\033[36m"
	ColorWhite   = "\033[37m"

	ColorBold    = "\033[1m"
	ColorDim     = "\033[2m"
	ColorItalic  = "\033[3m"
	ColorUnderline = "\033[4m"
	ColorBlink   = "\033[5m"
	ColorReverse = "\033[7m"

	BgBlack   = "\033[40m"
	BgRed     = "\033[41m"
	BgGreen   = "\033[42m"
	BgYellow  = "\033[43m"
	BgBlue    = "\033[44m"
	BgPurple  = "\033[45m"
	BgCyan    = "\033[46m"
	BgWhite   = "\033[47m"

	BgDarkGray = "\033[100m"
)

func ColorText(text, color string) string {
	return color + text + ColorReset
}

func BoldText(text string) string {
	return ColorBold + text + ColorReset
}

func GradientText(text string, startHue, endHue int) string {
	result := ""
	runes := []rune(text)
	for i, r := range runes {
		progress := float64(i) / float64(len(runes)-1)
		hue := startHue + int(float64(endHue-startHue)*progress)
		rgb := hslToRGB(hue, 70, 50)
		result += fmt.Sprintf("\033[38;2;%d;%d;%dm%c", rgb[0], rgb[1], rgb[2], r)
	}
	return result + ColorReset
}

func hslToRGB(h, s, l int) [3]int {
	c := (100 - abs(2*l-100)) * s / 100
	x := c * (100 - abs((h/60)%2-100)) / 100
	m := l - c/2

	var r, g, b int
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}

	return [3]int{
		(r + m) * 255 / 100,
		(g + m) * 255 / 100,
		(b + m) * 255 / 100,
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func PrintBanner() {
	banner := `
██╗     ██╗ █████╗  ██████╗ ████████╗██╗ █████╗ ███╗   ██╗
██║     ██║██╔══██╗██╔═══██╗╚══██╔══╝██║██╔══██╗████╗  ██║
██║     ██║███████║██║   ██║   ██║   ██║███████║██╔██╗ ██║
██║     ██║██╔══██║██║   ██║   ██║   ██║██╔══██║██║╚██╗██║
███████╗██║██║  ██║╚██████╔╝   ██║   ██║██║  ██║██║ ╚████║
╚══════╝╚═╝╚═╝  ╚═╝ ╚═════╝    ╚═╝   ╚═╝╚═╝  ╚═╝╚═╝  ╚═══╝
`
	fmt.Println(GradientText(banner, 200, 320))
	fmt.Println(ColorText("=== TCP/UDP Concurrent Chat Client ===", ColorCyan))
	fmt.Println()
}

func PrintLoadingAnimation(duration time.Duration, message string) {
	frames := []string{"|", "/", "-", "\\"}
	start := time.Now()
	i := 0

	for time.Since(start) < duration {
		fmt.Printf("\r%s %s", message, frames[i%len(frames)])
		time.Sleep(100 * time.Millisecond)
		i++
	}
	fmt.Printf("\r%s ✓\n", message)
}

func PrintSuccess(message string) {
	fmt.Printf("%s %s\n", ColorText("[✓]", ColorGreen), message)
}

func PrintError(message string) {
	fmt.Printf("%s %s\n", ColorText("[✗]", ColorRed), message)
}

func PrintInfo(message string) {
	fmt.Printf("%s %s\n", ColorText("[*]", ColorCyan), message)
}

func PrintWarning(message string) {
	fmt.Printf("%s %s\n", ColorText("[!]", ColorYellow), message)
}

func PrintSystemMessage(message string) {
	fmt.Printf("%s %s\n", ColorText("[系统]", ColorPurple), message)
}

func PrintChatMessage(from, content, timeStr string, isPrivate bool) {
	if isPrivate {
		fmt.Printf("%s [%s] %s: %s\n",
			ColorText("[私聊]", ColorPurple),
			ColorText(timeStr, ColorDim),
			ColorText(from, ColorCyan),
			content)
	} else {
		fmt.Printf("%s [%s] %s: %s\n",
			ColorText("[广播]", ColorGreen),
			ColorText(timeStr, ColorDim),
			ColorText(from, ColorCyan),
			content)
	}
}
