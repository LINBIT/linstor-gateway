// Package rest provides the REST API to create highly-available iSCSI targets.
package rest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	log "github.com/sirupsen/logrus"

	"github.com/LINBIT/linstor-gateway/pkg/iscsi"
	"github.com/LINBIT/linstor-gateway/pkg/nfs"
	"github.com/LINBIT/linstor-gateway/pkg/nvmeof"

	"github.com/gorilla/mux"
	"github.com/rs/cors"
)

type server struct {
	router *mux.Router
	iscsi  *iscsi.ISCSI
	nfs    *nfs.NFS
	nvmeof *nvmeof.NVMeoF
	sync.Mutex
}

// Error is the type that is returned in case of an error.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e Error) Error() string {
	return e.Message
}

// Errorf takes a StatusCode, a ResponseWriter and a format string.
// It sets up the REST response and writes it to the ResponseWriter
// It also sets the according error code.
func Errorf(code int, w http.ResponseWriter, format string, a ...interface{}) (n int, err error) {
	e := Error{
		Code:    http.StatusText(code),
		Message: fmt.Sprintf(format, a...),
	}

	b, err := json.Marshal(&e)
	if err != nil {
		return 0, err
	}

	w.WriteHeader(code)
	return fmt.Fprint(w, string(b))
}

func MustError(code int, w http.ResponseWriter, format string, a ...interface{}) {
	_, err := Errorf(code, w, format, a...)
	if err != nil {
		log.WithError(err).Warn("failed to write error response")
	}
}

// ListenAndServe is the entry point for the REST API
func ListenAndServe(addr string, controllers []string, token string, allowedOrigins []string) {
	iscsi, err := iscsi.New(controllers, token)
	if err != nil {
		log.Fatalf("Failed to initialize ISCSI: %v", err)
	}
	nfs, err := nfs.New(controllers, token)
	if err != nil {
		log.Fatalf("Failed to initialize NFS: %v", err)
	}
	nvmeof, err := nvmeof.New(controllers, token)
	if err != nil {
		log.Fatalf("Failed to initialize NVMeoF: %v", err)
	}
	s := &server{
		router: mux.NewRouter(),
		iscsi:  iscsi,
		nfs:    nfs,
		nvmeof: nvmeof,
	}

	s.routes()

	c := NewCORS(allowedOrigins)
	log.Fatal(http.ListenAndServe(addr, c.Handler(s.router)))
}

// NewCORS returns the CORS handling of the REST API, which allows requests
// from the given origins only.
func NewCORS(allowedOrigins []string) *cors.Cors {
	opts := cors.Options{
		AllowedMethods: []string{
			http.MethodGet,
			http.MethodPost,
			http.MethodPut,
			http.MethodDelete,
		},
		AllowedHeaders: []string{
			"Origin",
			"Content-Type",
			"Access-Control-Request-Private-Network",
		},
		AllowPrivateNetwork: true,
	}

	// If allowedOrigins is provided, use it. If empty, explicitly deny all
	// origins by providing an AllowOriginFunc that always returns false.
	if len(allowedOrigins) > 0 {
		opts.AllowedOrigins = allowedOrigins
	} else {
		opts.AllowedOrigins = []string{}
		opts.AllowOriginFunc = func(origin string) bool { return false }
	}

	if len(allowedOrigins) > 0 {
		log.Debugf("CORS: AllowedOrigins=%v", allowedOrigins)
	} else {
		log.Debugf("CORS: No origins allowed")
	}
	return cors.New(opts)
}
