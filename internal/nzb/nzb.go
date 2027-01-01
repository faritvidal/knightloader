// Package nzb reads .nzb files: the list of files a Usenet release consists
// of, and for each the articles its parts were posted in.
package nzb

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/nntp"
)

// NZB is one parsed .nzb.
type NZB struct {
	// Meta holds the <head> entries, such as "title" and "password", by type.
	Meta  map[string]string
	Files []File
}

// File is one file of the release.
type File struct {
	Subject string
	Poster  string
	// Posted is when the file was posted, zero when the .nzb does not say.
	Posted time.Time
	Groups []string
	// Segments are the file's articles in part order, each number once.
	Segments []Segment
	// Name is taken from the subject, the quoted name in it where there is one.
	Name string
}

// Segment is one article.
type Segment struct {
	Number int
	// Bytes is the article's size as posted, yEnc overhead included.
	Bytes int64
	// ID is the message id without angle brackets.
	ID string
}

// Bytes adds up the file's articles: its size before decoding, a few percent
// above the file's own.
func (f File) Bytes() int64 {
	var n int64
	for _, s := range f.Segments {
		n += s.Bytes
	}
	return n
}

// ErrEmpty is an .nzb that lists no file with an article in it.
var ErrEmpty = errors.New("nzb: the file lists nothing to download")

type xmlMeta struct {
	Type  string `xml:"type,attr"`
	Value string `xml:",chardata"`
}

type xmlSegment struct {
	Bytes  int64  `xml:"bytes,attr"`
	Number int    `xml:"number,attr"`
	ID     string `xml:",chardata"`
}

// maxMeta is how many <head> entries are kept. Indexers write a handful.
const maxMeta = 1000

// Parse reads an .nzb. Files without articles are left out, and a segment
// listed twice is kept once. Two files of one name get a number added to the
// second, so neither overwrites the other on disk.
//
// It reads element by element, since a document of empty elements takes many
// times its own size as a whole.
func Parse(data []byte) (*NZB, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	// Indexers write ISO-8859-1 as often as UTF-8; the names that matter are
	// ASCII either way.
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	d.Strict = false

	out := &NZB{Meta: map[string]string{}}
	taken := map[string]int{}
	var f *File
	for depth := 0; ; {
		tok, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("nzb: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch {
			case t.Name.Local == "file":
				f = newFile(t)
				depth++
			case t.Name.Local == "meta":
				err = readMeta(d, t, out.Meta)
			case t.Name.Local == "group" && f != nil:
				err = f.readGroup(d, t)
			case t.Name.Local == "segment" && f != nil:
				err = f.readSegment(d, t)
			default:
				depth++
			}
			if err != nil {
				return nil, fmt.Errorf("nzb: %w", err)
			}
		case xml.EndElement:
			depth--
			if t.Name.Local == "file" && f != nil {
				if f.settle() {
					f.Name = uniqueName(NameFromSubject(f.Subject), taken)
					out.Files = append(out.Files, *f)
				}
				f = nil
			}
			if depth > 0 {
				continue
			}
			if len(out.Files) == 0 {
				return nil, ErrEmpty
			}
			return out, nil
		}
	}
}

func newFile(start xml.StartElement) *File {
	f := &File{}
	for _, a := range start.Attr {
		v := strings.TrimSpace(a.Value)
		switch a.Name.Local {
		case "subject":
			f.Subject = v
		case "poster":
			f.Poster = v
		case "date":
			if sec, err := strconv.ParseInt(v, 10, 64); err == nil && sec > 0 {
				f.Posted = time.Unix(sec, 0).UTC()
			}
		}
	}
	return f
}

func readMeta(d *xml.Decoder, start xml.StartElement, into map[string]string) error {
	var m xmlMeta
	if err := d.DecodeElement(&m, &start); err != nil {
		return err
	}
	if t := strings.ToLower(strings.TrimSpace(m.Type)); t != "" && len(into) < maxMeta {
		into[t] = strings.TrimSpace(m.Value)
	}
	return nil
}

func (f *File) readGroup(d *xml.Decoder, start xml.StartElement) error {
	var g string
	if err := d.DecodeElement(&g, &start); err != nil {
		return err
	}
	if g = strings.TrimSpace(g); g != "" {
		f.Groups = append(f.Groups, g)
	}
	return nil
}

func (f *File) readSegment(d *xml.Decoder, start xml.StartElement) error {
	var s xmlSegment
	if err := d.DecodeElement(&s, &start); err != nil {
		return err
	}
	id := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(s.ID), "<"), ">")
	if id != "" && s.Number > 0 {
		// No article is larger than the client takes, and a size made up
		// beyond that would count towards the file's.
		f.Segments = append(f.Segments, Segment{Number: s.Number, Bytes: min(max(s.Bytes, 0), nntp.MaxArticle), ID: id})
	}
	return nil
}

// settle puts the segments in part order, the first of each number, and
// reports whether there are any.
func (f *File) settle() bool {
	slices.SortStableFunc(f.Segments, func(a, b Segment) int { return cmp.Compare(a.Number, b.Number) })
	f.Segments = slices.CompactFunc(f.Segments, func(a, b Segment) bool { return a.Number == b.Number })
	return len(f.Segments) > 0
}

var (
	quoted = regexp.MustCompile(`"([^"]+)"`)
	// A subject without quotes usually still ends in the name, its part count
	// and "yEnc": `Show.S01E01.mkv (1/50) yEnc` or `[3/9] Show.r00 yEnc (1/50)`.
	bare = regexp.MustCompile(`([^\s"\[\]()]+\.[A-Za-z0-9]{1,10})(?:\s*\(\d+/\d+\))?\s+yEnc`)
)

// NameFromSubject finds the file name in a posting's subject: the text in
// quotes where there is any, else the word before "yEnc", else the subject
// itself. It never holds a folder.
func NameFromSubject(subject string) string {
	name := ""
	if m := quoted.FindStringSubmatch(subject); m != nil {
		name = m[1]
	} else if m := bare.FindStringSubmatch(subject); m != nil {
		name = m[1]
	} else {
		name = subject
	}
	name = path.Base(strings.ReplaceAll(strings.TrimSpace(name), `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, ". ")
	if name == "" || name == "/" {
		return "file"
	}
	return name
}

func uniqueName(name string, taken map[string]int) string {
	key := strings.ToLower(name)
	n := taken[key]
	taken[key] = n + 1
	if n == 0 {
		return name
	}
	ext := path.Ext(name)
	return fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), n+1, ext)
}

var recoveryVolume = regexp.MustCompile(`(?i)\.vol\d+[+-]\d+\.par2$`)

// IsRecoveryVolume reports whether name is a par2 recovery volume, which a
// repair needs and a whole download does not. The index file, name.par2, is
// not one.
func IsRecoveryVolume(name string) bool {
	return recoveryVolume.MatchString(name)
}
