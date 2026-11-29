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

// snapshot 保存一次采样快照，供状态条、悬停提示与菜单展示。
type snapshot struct {
	net   netspeed.Reading
	hw    sensors.Reading
	today history.Day
	// conns 为菜单中列出的可选网络连接。
	conns []netspeed.Interface
}

// values 提取状态条各监控项的格式化显示文本。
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

// tooltip 生成状态条的悬停提示：包含今日流量和全部完整读数，缺失项旁附带原因。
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

// connectionChoice 表示连接菜单中的一项：对应的适配器描述（空字符串表示自动选择）、
// 显示标签及当前是否选中。
type connectionChoice struct {
	desc, label string
	checked     bool
}

// connectionChoices 生成连接菜单选项列表：首项为自动选择（附带当前正在统计的连接名称），
// 随后为当前已连接的网卡，最后在已选连接未连接时追加该连接项。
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

// connectionName 返回连接在菜单与悬停提示中的显示名称。
func connectionName(i netspeed.Interface) string {
	if i.Alias == "" || i.Alias == i.Description {
		return i.Description
	}
	return i.Alias + "（" + i.Description + "）"
}
