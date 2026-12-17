package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/mejango/croptop/internal/ipfs"
)

func (s *Server) moveSite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		From, To             string
		BackedUp, PrepareENS bool
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
		writeErr(w, 400, errors.New("invalid site move"))
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	site, ok := s.site(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	result, err := s.Pub.Move(ctx, site.ID, in.From, in.To, in.BackedUp)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	out := map[string]any{"cid": result.CID, "sequence": result.Sequence, "movedTo": in.To}
	if in.PrepareENS && site.Domain != nil {
		update, err := ipfs.PrepareENSUpdate(ctx, *site.Domain, in.From, in.To)
		if err != nil {
			out["ensError"] = err.Error()
		} else {
			out["ens"] = update
		}
	}
	writeJSON(w, 200, out)
}
