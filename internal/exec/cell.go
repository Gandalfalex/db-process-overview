package exec

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"runbook/internal/project"
)

// Cell formats a driver-independent value of a column of Oracle type typ:
// a string, or nil for NULL.
//
// Times: DATE and TIMESTAMP carry no zone and are shown as stored; zoned
// types are converted to Europe/Berlin (the session zone is set to it too).
func Cell(v any, typ string) any {
	switch v := v.(type) {
	case nil:
		return nil
	case []byte:
		if utf8.Valid(v) {
			return string(v)
		}
		const maxHex = 64
		if len(v) > maxHex {
			return fmt.Sprintf("\\x%s… (%d bytes)", hex.EncodeToString(v[:maxHex]), len(v))
		}
		return "\\x" + hex.EncodeToString(v)
	case string:
		return v
	case time.Time:
		if strings.Contains(typ, "TIME ZONE") {
			return v.In(project.Zone).Format("2006-01-02 15:04:05.999999 Z07:00")
		}
		if typ == "DATE" {
			return v.Format(time.DateTime) // an Oracle DATE has a time of day
		}
		return v.Format("2006-01-02 15:04:05.999999")
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(v), 'f', -1, 32)
	}
	return fmt.Sprint(v)
}
