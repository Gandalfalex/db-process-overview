package project

import (
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Europe/Berlin without zoneinfo in the image
)

// Param types.
const (
	TypeString   = "string"
	TypeInt      = "int"
	TypeNumber   = "number"
	TypeDate     = "date"
	TypeDatetime = "datetime"
)

var paramTypes = []string{TypeString, TypeInt, TypeNumber, TypeDate, TypeDatetime}

// ParamTypes lists the param types.
func ParamTypes() []string { return slices.Clone(paramTypes) }

// Zone is the time zone dates and times are entered and shown in.
var Zone = mustZone("Europe/Berlin")

func mustZone(name string) *time.Location {
	z, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return z
}

func (p *Param) validate() []error {
	var errs []error
	if p.Type == "" {
		p.Type = TypeString
	}
	if !slices.Contains(paramTypes, p.Type) {
		errs = append(errs, fmt.Errorf("unknown type %q (%s)", p.Type, strings.Join(paramTypes, ", ")))
		return errs
	}
	if p.Pattern != "" {
		if _, err := regexp.Compile(anchored(p.Pattern)); err != nil {
			errs = append(errs, fmt.Errorf("pattern: %w", err))
		}
	}
	if p.Default != nil {
		if p.Required {
			errs = append(errs, errors.New("required and default exclude each other"))
		}
		if _, err := p.Convert(*p.Default); err != nil {
			errs = append(errs, fmt.Errorf("default: %w", err))
		}
	}
	for _, o := range p.Options {
		if _, err := p.convert(o); err != nil {
			errs = append(errs, fmt.Errorf("option %q: %w", o, err))
		}
	}
	return errs
}

func anchored(pattern string) string { return `^(?:` + pattern + `)$` }

// Convert checks one raw value and turns it into the value bound to the
// statement. An empty value is not handled here; see Bind.
func (p *Param) Convert(raw string) (any, error) {
	if len(p.Options) > 0 && !slices.Contains(p.Options, raw) {
		return nil, fmt.Errorf("must be one of %s", strings.Join(p.Options, ", "))
	}
	if p.Pattern != "" && !regexp.MustCompile(anchored(p.Pattern)).MatchString(raw) {
		return nil, fmt.Errorf("does not match %s", p.Pattern)
	}
	return p.convert(raw)
}

func (p *Param) convert(raw string) (any, error) {
	switch p.Type {
	case TypeInt:
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, errors.New("must be a whole number")
		}
		return n, nil
	case TypeNumber:
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, errors.New("must be a number")
		}
		return f, nil
	case TypeDate:
		t, err := time.ParseInLocation(time.DateOnly, raw, Zone)
		if err != nil {
			return nil, errors.New("must be a date (YYYY-MM-DD)")
		}
		return t, nil
	case TypeDatetime:
		return parseDatetime(raw)
	}
	return raw, nil
}

var datetimeLayouts = []string{
	"2006-01-02T15:04", "2006-01-02T15:04:05", // <input type=datetime-local>
	"2006-01-02 15:04", time.DateTime,
}

func parseDatetime(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.In(Zone), nil
	}
	for _, l := range datetimeLayouts {
		if t, err := time.ParseInLocation(l, raw, Zone); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("must be a date and time (YYYY-MM-DD HH:MM)")
}

// ParamError lists what is wrong with the values of a run, by param name.
type ParamError map[string]string

func (e ParamError) Error() string {
	var b strings.Builder
	b.WriteString("invalid parameters: ")
	for i, k := range slices.Sorted(maps.Keys(e)) {
		if i > 0 {
			b.WriteString("; ")
		}
		b.WriteString(k + ": " + e[k])
	}
	return b.String()
}

// Bind checks raw values against the query's params and returns the bind
// arguments plus the values actually used (defaults filled in), which is
// what makes a run reproducible. Empty values count as absent; an absent
// optional param without default binds NULL.
func (q *Query) Bind(raw map[string]string) (args []any, used map[string]string, err error) {
	perr := ParamError{}
	used = map[string]string{}
	for k := range raw {
		if q.Param(k) == nil {
			perr[k] = "unknown parameter"
		}
	}
	for _, p := range q.Params {
		v := strings.TrimSpace(lookupFold(raw, p.Name))
		if v == "" && p.Default != nil {
			v = *p.Default
		}
		if v == "" {
			if p.Required {
				perr[p.Name] = "required"
				continue
			}
			args = append(args, sql.Named(p.Name, nil))
			continue
		}
		val, err := p.Convert(v)
		if err != nil {
			perr[p.Name] = err.Error()
			continue
		}
		used[p.Name] = v
		args = append(args, sql.Named(p.Name, val))
	}
	if len(perr) > 0 {
		return nil, nil, perr
	}
	return args, used, nil
}

func lookupFold(m map[string]string, key string) string {
	if v, ok := m[key]; ok {
		return v
	}
	for k, v := range m {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return ""
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }
