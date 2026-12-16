package bundle

import (
	"bytes"
	"encoding/json"
	"testing"
)

// FuzzVerify feeds arbitrary bytes to Verify as if they were a bundle. A bundle
// comes from someone else, so Verify must never panic, and must call input good
// only when it is exactly the canonical spelling of a document that has a
// matching digest.
func FuzzVerify(f *testing.F) {
	w := newWorld(f)
	_, raw := w.valid(f)
	f.Add(raw)
	f.Add(raw[:len(raw)/2])
	f.Add(bytes.Replace(raw, []byte(`"version":1`), []byte(`"version":2`), 1))
	f.Add(bytes.Replace(raw, []byte(`"records":[`), []byte(`"records":[null,`), 1))
	f.Add([]byte(`{"format":"zaslon-audit-bundle","version":1}`))
	f.Add([]byte("{}"))
	f.Add([]byte(""))
	f.Fuzz(func(t *testing.T, data []byte) {
		r := Verify(w.cfg, data, w.signer.pubHex())
		if !r.OK() {
			if len(r.Problems) == 0 {
				t.Fatal("not ok without a problem")
			}
			return
		}
		var d Document
		if err := json.Unmarshal(data, &d); err != nil {
			t.Fatalf("accepted what does not parse: %v", err)
		}
		again, err := encode(d)
		if err != nil || !bytes.Equal(again, data) {
			t.Fatal("accepted a spelling that is not canonical")
		}
		if r.Info.Entries < 1 || r.Info.Entries+r.Info.Omitted != len(d.Records) || r.Info.Trust != TrustPinned {
			t.Fatalf("an accepted bundle has an odd summary: %+v", r.Info)
		}
	})
}
