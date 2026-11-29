//go:build windows

package netspeed

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// InterfaceAndOperStatusFlags 中标记过滤驱动层的位。
const filterInterfaceFlag = 0x2

// ReadTable 读取系统 64 位计数器网卡表。
func ReadTable() ([]Interface, error) {
	var t *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfEntryNormal, &t); err != nil {
		return nil, err
	}
	defer windows.FreeMibTable(unsafe.Pointer(t))
	if t.NumEntries == 0 {
		return nil, nil
	}
	rows := unsafe.Slice(&t.Table[0], t.NumEntries)
	out := make([]Interface, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		out = append(out, Interface{
			LUID:        r.InterfaceLuid,
			Alias:       windows.UTF16ToString(r.Alias[:]),
			Description: windows.UTF16ToString(r.Description[:]),
			Type:        r.Type,
			Up:          r.OperStatus == windows.IfOperStatusUp,
			Filter:      r.InterfaceAndOperStatusFlags&filterInterfaceFlag != 0,
			In:          r.InOctets,
			Out:         r.OutOctets,
		})
	}
	return out, nil
}
