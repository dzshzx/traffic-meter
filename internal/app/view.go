package app

import (
	"fmt"
	"strings"

	"github.com/dzshzx/traffic-meter/internal/format"
	"github.com/dzshzx/traffic-meter/internal/history"
	"github.com/dzshzx/traffic-meter/internal/netspeed"
	"github.com/dzshzx/traffic-meter/internal/sensors"
	"github.com/dzshzx/traffic-meter/internal/strip"
)

// snapshot is one capture: what the strip, its tooltip and the menu show.
type snapshot struct {
	net   netspeed.Reading
	hw    sensors.Reading
	today history.Day
	// conns are the connections the menu offers.
	conns []netspeed.Interface
}

// values are the strip's figures.
func values(s snapshot) map[strip.Item]string {
	return map[strip.Item]string{
		strip.Up:       format.Speed(s.net.UpSpeed),
		strip.Down:     format.Speed(s.net.DownSpeed),
		strip.CPUUsage: format.Percent(s.hw.CPUUsage.V, s.hw.CPUUsage.OK),
		strip.CPUTemp:  format.Temperature(s.hw.CPUTemp.V, s.hw.CPUTemp.OK),
		strip.GPUTemp:  format.Temperature(s.hw.GPUTemp.V, s.hw.GPUTemp.OK),
		strip.Memory:   memoryValue(s.hw),
		strip.CPUFreq:  format.Frequency(s.hw.CPUFreq.V, s.hw.CPUFreq.OK),
		strip.Today:    format.Size(s.today.Total()),
	}
}

func memoryValue(hw sensors.Reading) string {
	if !hw.MemOK {
		return format.Missing
	}
	return format.Size(hw.MemUsed)
}

// tooltip is the strip's tooltip: today's traffic and every figure in
// full, with the reason beside any that is missing.
func tooltip(s snapshot) string {
	var b strings.Builder
	t := s.today
	fmt.Fprintf(&b, "今日流量：%s（上传 %s / 下载 %s）", format.Amount(t.Total()), format.Amount(t.Up), format.Amount(t.Down))
	if s.net.OK {
		fmt.Fprintf(&b, "\n网络连接：%s", connectionName(s.net.Interface))
		fmt.Fprintf(&b, "\n上传 %s　下载 %s", format.Speed(s.net.UpSpeed), format.Speed(s.net.DownSpeed))
	} else {
		b.WriteString("\n网络连接：没有已连接的网络")
	}
	line := func(name string, v sensors.Value, text string) {
		if v.OK {
			fmt.Fprintf(&b, "\n%s：%s", name, text)
		} else {
			fmt.Fprintf(&b, "\n%s：%s（%s）", name, format.Missing, v.Reason)
		}
	}
	hw := s.hw
	line("CPU 使用率", hw.CPUUsage, format.Percent(hw.CPUUsage.V, true))
	line("CPU 温度", hw.CPUTemp, fmt.Sprintf("平均 %s，最高 %s",
		format.Temperature(hw.CPUTemp.V, true), format.Temperature(hw.CPUTempMax.V, true)))
	line("CPU 频率", hw.CPUFreq, format.Frequency(hw.CPUFreq.V, true))
	line("显卡温度", hw.GPUTemp, format.Temperature(hw.GPUTemp.V, true))
	if hw.MemOK {
		fmt.Fprintf(&b, "\n内存：%s / %s（%.0f%%）", format.Amount(hw.MemUsed), format.Amount(hw.MemTotal), hw.MemPercent())
	}
	return b.String()
}

// connectionChoice is one entry of the connection menu: the description
// it chooses ("" for the automatic choice), its label and whether it is
// the one chosen.
type connectionChoice struct {
	desc, label string
	checked     bool
}

// connectionChoices lists the automatic choice, naming the connection it
// counts now, then the connected interfaces, then the chosen one when it
// is not connected.
func connectionChoices(s snapshot, chosen string) []connectionChoice {
	auto := "自动选择"
	if s.net.OK && chosen == "" {
		auto += "（当前：" + connectionName(s.net.Interface) + "）"
	}
	out := []connectionChoice{{"", auto, chosen == ""}}
	listed := false
	for _, c := range s.conns {
		listed = listed || c.Description == chosen
		out = append(out, connectionChoice{c.Description, connectionName(c), c.Description == chosen})
	}
	if chosen != "" && !listed {
		out = append(out, connectionChoice{chosen, chosen + "（未连接）", true})
	}
	return out
}

// connectionName is how the menu and the tooltip name a connection.
func connectionName(i netspeed.Interface) string {
	if i.Alias == "" || i.Alias == i.Description {
		return i.Description
	}
	return i.Alias + "（" + i.Description + "）"
}
