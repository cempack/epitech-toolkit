package mem

import (
	"regexp"
	"strings"
)

// Section groups the records of a report.
type Section string

const (
	Crash  Section = "crash"
	Error  Section = "error"
	Leak   Section = "leak"
	OpenFD Section = "fd"
)

// Record is one problem: what happened, where in your code, and where the
// memory came from.
type Record struct {
	Section Section
	Serious bool   // ✗ (counted as a problem) or ! (worth a look)
	Title   string // "reads 1 byte outside valid memory"
	Where   string // "display.c:42 in print_name"
	Note    string // "address 0x0: a NULL pointer"
	Label   string // "block allocated at"
	Origin  string // "parse.c:18 in add_entry"
}

// Report is a parsed valgrind or sanitizer log.
type Report struct {
	Records   []Record
	Heap      string // "12 allocs, 12 frees, 1,024 bytes allocated"
	Reachable string // "64 bytes in 1 blocks"
	Ran       bool   // the tool ran the program (valgrind's ERROR SUMMARY is there)
}

// Problems counts the ✗ records, Warnings the ! ones, leaving out errors
// that are the crash itself.
func (r Report) Counts() (problems, warnings int) {
	for _, rec := range r.Shown() {
		if rec.Serious {
			problems++
		} else {
			warnings++
		}
	}
	return
}

// Shown are the records to print: an invalid access that crashed the
// program is shown once, as the crash.
func (r Report) Shown() []Record {
	crashed := map[string]bool{}
	for _, rec := range r.Records {
		if rec.Section == Crash && rec.Where != "" {
			crashed[rec.Where] = true
		}
	}
	var out []Record
	for _, rec := range r.Records {
		if rec.Section == Error && rec.Where != "" && crashed[rec.Where] {
			continue
		}
		out = append(out, rec)
	}
	return out
}

var (
	vgPrefix   = regexp.MustCompile(`^==\d+== ?`)
	frameFile  = regexp.MustCompile(`\(([^():]+\.c):(\d+)\)`)
	frameName  = regexp.MustCompile(`^ *(?:at|by) 0x[0-9A-Fa-f]+: `)
	invalidRW  = regexp.MustCompile(`^Invalid (read|write) of size (\d+)`)
	leakLine   = regexp.MustCompile(`bytes in [0-9,]+ blocks are (definitely|indirectly|possibly) lost`)
	openFD     = regexp.MustCompile(`^Open file descriptor (\d+):\s*(.*)$`)
	signalLine = regexp.MustCompile(`signal \d+ \(([A-Z0-9]+)\)`)
	frameLine  = regexp.MustCompile(`^ +(at|by) 0x`)
	noteLine   = regexp.MustCompile(`^ [A-Z]`)
	addrNote   = regexp.MustCompile(`^Address 0x[0-9a-f]+ is `)
)

// frame is "+file.c:12 in name" for a frame in your code (a .c of the
// project), "-…" for another frame with a file, "" for one without.
func frame(line string, sources map[string]bool) string {
	m := frameFile.FindStringSubmatch(line)
	if m == nil || strings.HasPrefix(m[1], "vg_") {
		return ""
	}
	name := frameName.ReplaceAllString(line, "")
	if i := strings.Index(name, " ("); i >= 0 {
		name = name[:i]
	}
	mark := "-"
	if sources[m[1]] {
		mark = "+"
	}
	return mark + m[1] + ":" + m[2] + " in " + name
}

// pick keeps the first frame in your code, else the first frame at all.
func pick(current, f string) string {
	if f == "" {
		return current
	}
	if current == "" || (current[0] == '-' && f[0] == '+') {
		return f
	}
	return current
}

func plural(n string) string {
	if n == "1" {
		return n + " byte"
	}
	return n + " bytes"
}

// ParseValgrind turns valgrind's log into records. sources are the base
// names of the project's .c files (valgrind names files without their
// directory); logFile is the log's own path (its descriptor isn't the
// program's).
func ParseValgrind(log string, sources map[string]bool, logFile string) Report {
	var rep Report
	var cur Record
	var where, origin string
	active, skip, inOrigin := false, false, false
	seen := map[string]bool{}
	flush := func() {
		if active && !skip && cur.Title != "" {
			if len(where) > 0 {
				cur.Where = where[1:]
			}
			if len(origin) > 0 {
				cur.Origin = origin[1:]
			}
			key := string(cur.Section) + cur.Title + cur.Where
			if !seen[key] {
				seen[key] = true
				rep.Records = append(rep.Records, cur)
			}
		}
		cur = Record{}
		where, origin = "", ""
		active, skip, inOrigin = false, false, false
	}
	errorRec := func(title string) {
		flush()
		cur = Record{Section: Error, Serious: true, Title: title}
		active = true
	}
	for _, raw := range strings.Split(log, "\n") {
		line := vgPrefix.ReplaceAllString(raw, "")
		if strings.Contains(line, "ERROR SUMMARY") {
			rep.Ran = true
		}
		if i := strings.Index(line, "total heap usage:"); i >= 0 {
			rep.Heap = strings.TrimSpace(line[i+len("total heap usage:"):])
		}
		if i := strings.Index(line, "still reachable:"); i >= 0 {
			rep.Reachable = strings.TrimSpace(line[i+len("still reachable:"):])
		}
		switch {
		case invalidRW.MatchString(line):
			m := invalidRW.FindStringSubmatch(line)
			verb := "reads"
			if m[1] == "write" {
				verb = "writes"
			}
			errorRec(verb + " " + plural(m[2]) + " outside valid memory")
		case strings.HasPrefix(line, "Invalid free()"):
			errorRec("frees memory that is not allocated (freed twice?)")
		case strings.HasPrefix(line, "Mismatched free()"):
			errorRec("frees memory with the wrong function")
		case strings.HasPrefix(line, "Conditional jump or move depends on uninitialised"):
			errorRec("a condition reads an uninitialised value")
		case strings.HasPrefix(line, "Use of uninitialised value"):
			errorRec("uses an uninitialised value")
		case strings.HasPrefix(line, "Syscall param "):
			f := strings.Fields(line)
			p := ""
			if len(f) > 2 {
				p = f[2]
			}
			errorRec("passes uninitialised bytes to " + p)
		case strings.HasPrefix(line, "Source and destination overlap"):
			errorRec(line)
		case strings.HasPrefix(line, "Argument ") && strings.Contains(line, " of function ") && strings.Contains(line, "has a fishy"):
			errorRec(line)
		case strings.HasPrefix(line, "Process terminating with default action of signal"):
			flush()
			sig := ""
			if m := signalLine.FindStringSubmatch(line); m != nil {
				sig = m[1]
			}
			var what string
			switch sig {
			case "SIGSEGV":
				what = "segmentation fault"
			case "SIGABRT":
				what = "abort"
			case "SIGFPE":
				what = "arithmetic error (division by zero?)"
			default:
				what = "killed by " + sig
			}
			cur = Record{Section: Crash, Serious: true, Title: what + " (" + sig + ")"}
			active = true
		case leakLine.MatchString(line):
			flush()
			title := line
			if i := strings.Index(title, " in loss record"); i >= 0 {
				title = title[:i]
			}
			title = strings.Replace(title, " are ", " ", 1)
			title = strings.Replace(title, " 1 blocks", " 1 block", 1)
			cur = Record{Section: Leak, Serious: !strings.Contains(line, "possibly"), Title: title, Label: "allocated at"}
			active, inOrigin = true, true
		case openFD.MatchString(line):
			flush()
			m := openFD.FindStringSubmatch(line)
			fd, target := m[1], strings.TrimSpace(m[2])
			title := "file descriptor " + fd
			if target != "" {
				title += " (" + target + ")"
			}
			cur = Record{Section: OpenFD, Title: title + " never closed", Label: "opened at"}
			active, inOrigin = true, true
			skip = fd == "0" || fd == "1" || fd == "2" || (logFile != "" && strings.Contains(line, logFile))
		case strings.HasPrefix(strings.TrimLeft(line, " "), "<inherited from parent>") && strings.HasPrefix(line, " ") && cur.Section == OpenFD:
			skip = true
		case frameLine.MatchString(line) && active:
			if inOrigin {
				origin = pick(origin, frame(line, sources))
			} else {
				where = pick(where, frame(line, sources))
			}
		case noteLine.MatchString(line) && active && cur.Note == "" && !strings.HasPrefix(line, " Block was alloc'd at"):
			text := line[1:]
			switch {
			case strings.HasPrefix(text, "Address 0x0 "), strings.HasPrefix(text, "Access not within mapped region at address 0x0"):
				cur.Note = "address 0x0: a NULL pointer"
			case addrNote.MatchString(text):
				cur.Note = addrNote.ReplaceAllString(text, "")
			case strings.HasPrefix(text, "Uninitialised value was created by a stack allocation"):
				cur.Label = "a local variable of"
			case strings.HasPrefix(text, "Uninitialised value was created by a heap allocation"):
				cur.Label = "allocated (and never set) at"
			case strings.HasPrefix(text, "Access not within mapped region"):
				cur.Note = text
			}
			null := cur.Note == "address 0x0: a NULL pointer"
			if strings.HasSuffix(text, "alloc'd") && cur.Label == "" && !null {
				cur.Label = "block allocated at"
			}
			if strings.HasSuffix(text, "free'd") && !null {
				cur.Label = "first freed at"
			}
			if cur.Label != "" {
				inOrigin = true
			}
		case strings.HasPrefix(line, " Block was alloc'd at"):
			// The block's origin follows; the label is set by the note.
		case line == "" || strings.HasPrefix(line, "HEAP SUMMARY") || strings.HasPrefix(line, "LEAK SUMMARY") ||
			strings.HasPrefix(line, "FILE DESCRIPTORS") || strings.HasPrefix(line, "ERROR SUMMARY"):
			flush()
		}
	}
	flush()
	return rep
}

var (
	sanError   = regexp.MustCompile(`ERROR: (AddressSanitizer|LeakSanitizer): (.*)$`)
	sanFrame   = regexp.MustCompile(`^\s*#\d+ 0x[0-9a-f]+ in (\S+) (\S+?):(\d+)(?::\d+)?$`)
	sanLeak    = regexp.MustCompile(`^(Direct|Indirect) leak of (\d+) byte\(s\) in (\d+) object\(s\) allocated from:`)
	ubsanError = regexp.MustCompile(`^(\S+?):(\d+):\d+: runtime error: (.*)$`)
	sanAccess  = regexp.MustCompile(`^(READ|WRITE) of size (\d+)`)
	sanRegion  = regexp.MustCompile(`^0x[0-9a-f]+ is located (.*)$`)
	sanAlloc   = regexp.MustCompile(`^(previously allocated|allocated|freed) by thread`)
)

// sanWhere is "+main.c:6 in main" for a sanitizer frame line.
func sanWhere(line string, sources map[string]bool) string {
	m := sanFrame.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	base := m[2]
	if i := strings.LastIndexByte(base, '/'); i >= 0 {
		base = base[i+1:]
	}
	if !strings.HasSuffix(base, ".c") {
		return ""
	}
	mark := "-"
	if sources[base] {
		mark = "+"
	}
	return mark + base + ":" + m[3] + " in " + m[1]
}

// ParseSanitizer turns AddressSanitizer, LeakSanitizer and
// UndefinedBehaviorSanitizer reports into records.
func ParseSanitizer(log string, sources map[string]bool) Report {
	var rep Report
	var cur *Record
	var where, origin string
	inOrigin := false
	flush := func() {
		if cur != nil {
			if where != "" {
				cur.Where = where[1:]
			}
			if origin != "" {
				cur.Origin = origin[1:]
			}
			rep.Records = append(rep.Records, *cur)
		}
		cur, where, origin, inOrigin = nil, "", "", false
	}
	for _, raw := range strings.Split(log, "\n") {
		line := strings.TrimRight(raw, "\r")
		if i := strings.Index(line, "ERROR: "); i >= 0 && strings.HasPrefix(line, "==") {
			line = line[i:]
		}
		switch {
		case sanError.MatchString(line):
			flush()
			m := sanError.FindStringSubmatch(line)
			if m[1] == "LeakSanitizer" {
				continue // the leaks follow, one by one
			}
			kind := m[2]
			if i := strings.Index(kind, " on "); i >= 0 {
				kind = kind[:i]
			}
			cur = &Record{Section: Error, Serious: true, Title: kind}
			if strings.HasPrefix(kind, "SEGV") {
				cur.Section = Crash
				cur.Title = "segmentation fault (SIGSEGV)"
				if strings.Contains(m[2], "address 0x000000000000") {
					cur.Note = "address 0x0: a NULL pointer"
				}
			}
		case sanLeak.MatchString(line):
			flush()
			m := sanLeak.FindStringSubmatch(line)
			kind := "definitely"
			if m[1] == "Indirect" {
				kind = "indirectly"
			}
			blocks := m[3] + " blocks"
			if m[3] == "1" {
				blocks = "1 block"
			}
			cur = &Record{Section: Leak, Serious: true, Title: m[2] + " bytes in " + blocks + " " + kind + " lost", Label: "allocated at"}
			inOrigin = true
		case ubsanError.MatchString(line):
			flush()
			m := ubsanError.FindStringSubmatch(line)
			base := m[1]
			if i := strings.LastIndexByte(base, '/'); i >= 0 {
				base = base[i+1:]
			}
			cur = &Record{Section: Error, Serious: true, Title: "undefined behaviour: " + m[3]}
			where = "+" + base + ":" + m[2]
			if !sources[base] {
				where = "-" + where[1:]
			}
		case cur != nil && sanAccess.MatchString(line):
			m := sanAccess.FindStringSubmatch(line)
			verb := "reads"
			if m[1] == "WRITE" {
				verb = "writes"
			}
			cur.Title = verb + " " + plural(m[2]) + " outside valid memory: " + cur.Title
		case cur != nil && sanRegion.MatchString(line) && cur.Note == "":
			cur.Note = "is located " + sanRegion.FindStringSubmatch(line)[1]
			inOrigin = true
		case cur != nil && sanAlloc.MatchString(line):
			m := sanAlloc.FindStringSubmatch(line)
			if !inOrigin || cur.Label == "" {
				switch m[1] {
				case "freed":
					cur.Label = "first freed at"
				default:
					cur.Label = "block allocated at"
				}
			}
			inOrigin = true
		case cur != nil && sanFrame.MatchString(line):
			f := sanWhere(line, sources)
			if inOrigin {
				origin = pick(origin, f)
			} else if cur.Section != Error || !strings.HasPrefix(cur.Title, "undefined behaviour") {
				where = pick(where, f)
			} else if f != "" && where != "" && strings.SplitN(f[1:], " in ", 2)[0] == where[1:] {
				// UBSan names the line; its first frame adds the function.
				where = f
			}
		case strings.HasPrefix(line, "SUMMARY: "):
			flush()
		}
	}
	flush()
	return rep
}
