package http

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/demolemo/meth"
	"github.com/demolemo/meth/parse"
	"github.com/demolemo/meth/sqlite"
)

type Server struct {
	server *http.Server
	token  string

	logger *log.Logger

	ms sqlite.MetricService
	vs sqlite.ValueService
}

func NewServer(db *sql.DB, token string, logger *log.Logger) *Server {
	s := &Server{
		&http.Server{
			Addr: ":8082",
		},
		token,
		logger,
		*sqlite.NewMetricService(db),
		*sqlite.NewValueService(db),
	}
	s.registerRoutes()
	return s
}

func (s *Server) registerRoutes() {
	mux := http.NewServeMux()
	// trying out two middlewares
	mux.Handle("GET /ping", s.basicLogging(s.basicAuth(http.HandlerFunc(s.handlePing))))
	mux.Handle("GET /metrics", s.basicLogging(s.basicAuth(http.HandlerFunc(s.handleMetricList))))
	mux.Handle("POST /metrics", s.basicLogging(s.basicAuth(http.HandlerFunc(s.handleMetricCreate))))
	mux.Handle("GET /metrics/{name}", s.basicLogging(s.basicAuth(http.HandlerFunc(s.handleMetricGet))))
	mux.Handle("GET /metics/{name}/values", s.basicLogging(s.basicAuth(http.HandlerFunc(s.HandleMetricGetValues))))
	mux.Handle("DELETE /metrics/{name}", s.basicLogging(s.basicAuth(http.HandlerFunc(s.handleMetricDelete))))
	mux.Handle("POST /metrics/{name}/import", s.basicLogging(s.basicAuth(http.HandlerFunc(s.handleMetricImport))))
	s.server.Handler = mux
}

func (s *Server) Serve() error {
	return s.server.ListenAndServe()
}

func (s *Server) basicAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenStr := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if tokenStr == s.token {
			// here we can write down who was authentificated on the server side
			// and using different user tokens inside of the logging
			// so we know for sure who was in. it's better to use basic auth for that
			s.logger.Printf("Someone pwned us, be careful there\n")
			next.ServeHTTP(w, r)
		} else {
			// server side logging could use some work
			s.logger.Printf("Someone was cockblocked because of the incorrect key\n")
			// you are being cockblocked here buddy
			w.Header().Set("WWW-Authenticate", `Basic realm="api"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
		}
	})
}

func (s *Server) basicLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// logging the data about the request before it's processed
		timeBefore := time.Now().Format(time.RFC3339)
		s.logger.Printf("[%s] URI: %s - request", timeBefore, r.RequestURI)
		next.ServeHTTP(w, r)
		// logging the data about the request after it's processed
		// think about how to do this carefully because we need to catch the response before
		// it's being written
		// timeAfter := time.Now().Format(time.RFC3339)
		// _ = timeAfter
		// s.logger.Printf("[%s] ResponseCode: %s, ", timeAfter, w.Header().Get("ResponseCode"))
	})
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	// ping method for checking accessability of the server
	w.Write(fmt.Appendf(nil, "OK\n"))
}

func (s *Server) handleMetricList(w http.ResponseWriter, r *http.Request) {
	// when we write LIMIT -1 in SQLite we get all records
	limit := -1
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			http.Error(w, "limit must be an integer", http.StatusBadRequest)
			return
		}
		limit = n
	}

	metrics, err := s.ms.GetMetrics(limit)
	if err != nil {
		errText := "getting metrics failed: " + err.Error()
		s.logError(w, errText, http.StatusBadRequest, "handleMetricList")
		return
	}
	s.writeJSON(w, http.StatusOK, metrics)
}

func (s *Server) handleMetricCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	// cap json size at 1MiB
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // cap body at 1 MiB
	dec := json.NewDecoder(r.Body)
	// a typo like {"nmae":...} becomes a 400, not a metric with an empty name
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		http.Error(w, "bad json: "+err.Error(), http.StatusBadRequest)
		return
	}

	// create metric pointer and pass it to creation method
	met := &meth.Metric{Name: in.Name}
	err := s.ms.CreateMetric(met)
	if err != nil {
		// write error to the request and log on a server side
		errText := "metric creation failed " + err.Error()
		s.logError(w, errText, http.StatusBadRequest, "handleMetricCreate")
		return
	}
	// write success to the request and log on a server side
	w.Write(fmt.Appendf(nil, "metric created, id: %d, name: %s\n", met.ID, met.Name))
	s.logger.Printf("handleMetricCreate success, id: %d, name: %s\n", met.ID, met.Name)
}

func (s *Server) handleMetricGet(w http.ResponseWriter, r *http.Request) {
	// decode metric id
	name := r.PathValue("name")

	// fetch metric from the db
	metric, err := s.ms.GetMetric(name)
	if err != nil {
		errText := "metric getting failed " + err.Error()
		s.logError(w, errText, http.StatusBadRequest, "handleMetricGet")
		return
	}
	// write JSON in the response and mark application type
	s.writeJSON(w, http.StatusOK, metric)
}

func (s *Server) HandleMetricGetValues(w http.ResponseWriter, r *http.Request) {
	// getting record limit from query, return all records by default
	limit := -1
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			http.Error(w, "limit must be an integer", http.StatusBadRequest)
			return
		}
		limit = n
	}

	// checking that such metric exists
	name := r.PathValue("name")
	metric, err := s.ms.GetMetric(name)
	if err != nil {
		errText := fmt.Sprintf("The following metric doesn't exist: %s", name) + err.Error()
		s.logError(w, errText, http.StatusBadRequest, "handleMetricGetValues")
		return
	}

	// getting metric values, throwing error if failing
	vals, err := s.vs.GetMetricValues(metric.ID, limit)
	if err != nil {
		errText := "Failed getting metric values " + err.Error()
		s.logError(w, errText, http.StatusBadRequest, "handleMetricGetValues")
		return
	}

	// writing values in the response, piece of cake
	s.writeJSON(w, http.StatusOK, vals)
}

func (s *Server) handleMetricDelete(w http.ResponseWriter, r *http.Request) {
	// get metric name from URL
	name := r.PathValue("name")

	// delete metric from the db
	err := s.ms.DeleteMetric(name)
	if err != nil {
		errText := "metric deletion failed: " + err.Error()
		s.logError(w, errText, http.StatusBadRequest, "handleMetricDelete")
		return
	}
	// TODO: log server success
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMetricImport(w http.ResponseWriter, r *http.Request) {
	// check the presence of the metric
	name := r.PathValue("name")
	m, err := s.ms.GetMetric(name)
	if err != nil {
		errText := "metric import failed: " + err.Error()
		s.logError(w, errText, http.StatusBadRequest, "handleMetricImport")
		return
	}

	// the name of the application where the file is exported from
	// all of them use slightly different formats
	q := r.URL.Query()
	src := q.Get("source")
	switch src {
	case "healthExportKit":
		// do some flow of importing from hek
		if name != "weight" {
			errText := "only importing weight is supported from HealthExportKit"
			s.logError(w, errText, http.StatusBadRequest, "handleMetricImport")
			return
		}
		// NOTE: do we really need the source written in there?
		// yeah, it's logical to parse source but we only use that in one place
		// there is no local usage for that, only the server side of the command

		// read metric values from the file in a specified format
		mvs, err := parse.HealthExportWeightFrom(
			http.MaxBytesReader(w, r.Body, 1<<32), "import command", m.ID,
		)
		if err != nil {
			s.logError(w, err.Error(), http.StatusBadRequest, "handleMetricImport")
			return
		}
		// import metric values in the db
		res, err := s.vs.CreateMetricValues(mvs)
		if err != nil {
			errText := "metric import failed: " + err.Error()
			s.logError(w, errText, http.StatusBadRequest, "handleMetricImport")
			return
		}
		// our happy path when we succefully run the weight update
		s.writeJSON(w, http.StatusOK, importResponse{
			Metric:    name,
			Inserted:  res.Inserted,
			Updated:   res.Updated,
			Unchanged: res.Unchanged,
		})
	case "":
		// do the basic flow of importing the metric from csv
		// probably need to specify the format
		s.logger.Printf("Nothing is going on, metric name: %s", name)
	default:
		errText := fmt.Sprintf("Not valid source: %s", src)
		s.logError(w, errText, http.StatusBadRequest, "handleMetricImport")
		return
	}
}

// the wire shape is this package's business, not the domain's, which is why
// meth.ImportResult is copied into it rather than tagged and marshalled
type importResponse struct {
	Metric    string `json:"metric"`
	Inserted  int    `json:"inserted"`
	Updated   int    `json:"updated"`
	Unchanged int    `json:"unchanged"`
}

func (s *Server) writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		s.logger.Printf("writing response: %v", err)
	}
	s.logger.Printf("JSON written succesfully!\n")
}

// {"error": "..."} is the shape appd already returns on the box, so one client
// can read a failure from either. JSONish meh answer
func (s *Server) writeError(w http.ResponseWriter, code int, err error) {
	s.logger.Printf("%d: %v", code, err)
	// log.Printf("%d: %v", code, err)
	s.writeJSON(w, code, map[string]string{"error": err.Error()})
}

func (s *Server) logError(w http.ResponseWriter, err string, code int, source string) {
	http.Error(w, err, code)
	s.logger.Printf("[%s] %s\n", source, err)
}
