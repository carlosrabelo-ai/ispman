package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/carlosrabelo/ispman/ispman/internal/auth"
	"github.com/carlosrabelo/ispman/ispman/internal/domain"
	"github.com/carlosrabelo/ispman/ispman/internal/radius"
	"github.com/carlosrabelo/ispman/ispman/internal/store"
)

func (s *Server) withAPIAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var sess *store.SessionInfo

		if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
			if info, err := s.store.GetSession(r.Context(), c.Value); err == nil {
				sess = info
			}
		}

		if sess == nil {
			if user, pass, ok := r.BasicAuth(); ok {
				op, err := s.store.GetOperatorByUsername(r.Context(), user)
				if err == nil && op.Active && auth.VerifyPassword(op.PasswordHash, pass) {
					sess = &store.SessionInfo{
						Operator:         op,
						ActiveProviderID: op.ProviderID,
					}
				}
			}
		}

		if sess == nil {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		prov, err := s.resolveProvider(r, sess)
		if err != nil && !domain.CanManageAllProviders(sess.Operator.Role) {
			writeJSONError(w, http.StatusForbidden, "provider not configured")
			return
		}

		ctx := context.WithValue(r.Context(), ctxSessionKey, sess)
		ctx = context.WithValue(ctx, ctxProviderKey, prov)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) apiProvidersList(w http.ResponseWriter, r *http.Request) {
	if !domain.CanManageAllProviders(sessionFromCtx(r).Operator.Role) {
		writeJSONError(w, http.StatusForbidden, "forbidden")
		return
	}
	list, err := s.store.ListProviders(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) apiProviderCreate(w http.ResponseWriter, r *http.Request) {
	if !domain.CanManageAllProviders(sessionFromCtx(r).Operator.Role) {
		writeJSONError(w, http.StatusForbidden, "forbidden")
		return
	}
	var p domain.Provider
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if !p.Active {
		p.Active = true
	}
	if err := s.store.CreateProvider(r.Context(), &p); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) apiProviderUpdate(w http.ResponseWriter, r *http.Request) {
	if !domain.CanManageAllProviders(sessionFromCtx(r).Operator.Role) {
		writeJSONError(w, http.StatusForbidden, "forbidden")
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var p domain.Provider
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	p.ID = id
	if err := s.store.UpdateProvider(r.Context(), &p); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) apiProviderResync(w http.ResponseWriter, r *http.Request) {
	if !domain.CanManageAllProviders(sessionFromCtx(r).Operator.Role) {
		writeJSONError(w, http.StatusForbidden, "forbidden")
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	count, err := radius.ResyncProvider(r.Context(), s.store.Pool(), id)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"resynced": count})
}

func (s *Server) apiPlansList(w http.ResponseWriter, r *http.Request) {
	prov := providerFromCtx(r)
	list, err := s.store.ListPlans(r.Context(), prov.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) apiPlanCreate(w http.ResponseWriter, r *http.Request) {
	if !domain.CanManageProvider(sessionFromCtx(r).Operator.Role) {
		writeJSONError(w, http.StatusForbidden, "forbidden")
		return
	}
	prov := providerFromCtx(r)
	var p domain.Plan
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	p.ProviderID = prov.ID
	if !p.Active {
		p.Active = true
	}
	if err := s.store.CreatePlan(r.Context(), &p); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) apiSubscribersList(w http.ResponseWriter, r *http.Request) {
	prov := providerFromCtx(r)
	list, err := s.store.ListSubscribers(r.Context(), prov.ID, r.URL.Query().Get("q"), r.URL.Query().Get("status"))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) apiSubscriberCreate(w http.ResponseWriter, r *http.Request) {
	if !domain.CanEditSubscribers(sessionFromCtx(r).Operator.Role) {
		writeJSONError(w, http.StatusForbidden, "forbidden")
		return
	}
	prov := providerFromCtx(r)
	var sub domain.Subscriber
	if err := json.NewDecoder(r.Body).Decode(&sub); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := s.store.CreateSubscriber(r.Context(), prov, &sub); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, sub)
}

func (s *Server) apiSubscriberGet(w http.ResponseWriter, r *http.Request) {
	prov := providerFromCtx(r)
	id, err := parseIDParam(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	sub, err := s.store.GetSubscriberByID(r.Context(), prov.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

func (s *Server) apiSubscriberUpdate(w http.ResponseWriter, r *http.Request) {
	if !domain.CanEditSubscribers(sessionFromCtx(r).Operator.Role) {
		writeJSONError(w, http.StatusForbidden, "forbidden")
		return
	}
	prov := providerFromCtx(r)
	id, err := parseIDParam(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var sub domain.Subscriber
	if err := json.NewDecoder(r.Body).Decode(&sub); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	sub.ID = id
	if err := s.store.UpdateSubscriber(r.Context(), prov, &sub); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "not found")
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

func (s *Server) apiSubscriberDelete(w http.ResponseWriter, r *http.Request) {
	if !domain.CanDeleteSubscribers(sessionFromCtx(r).Operator.Role) {
		writeJSONError(w, http.StatusForbidden, "forbidden")
		return
	}
	prov := providerFromCtx(r)
	id, err := parseIDParam(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := s.store.DeleteSubscriber(r.Context(), prov.ID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"deleted": "true"})
}

func (s *Server) apiSubscriberStatus(targetStatus string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !domain.CanManageLifecycle(sessionFromCtx(r).Operator.Role) {
			writeJSONError(w, http.StatusForbidden, "forbidden")
			return
		}
		prov := providerFromCtx(r)
		id, err := parseIDParam(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid id")
			return
		}
		sub, err := s.store.SetSubscriberStatus(r.Context(), prov.ID, id, targetStatus)
		if errors.Is(err, store.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "not found")
			return
		}
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, sub)
	}
}

func (s *Server) apiRadiusOnline(w http.ResponseWriter, r *http.Request) {
	prov := providerFromCtx(r)
	list, err := s.store.ListOnlineSessions(r.Context(), prov.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) apiRadiusIPs(w http.ResponseWriter, r *http.Request) {
	if !domain.CanManageLifecycle(sessionFromCtx(r).Operator.Role) {
		writeJSONError(w, http.StatusForbidden, "forbidden")
		return
	}
	prov := providerFromCtx(r)
	list, err := s.store.ListStaticIPs(r.Context(), prov.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) apiReportView(w http.ResponseWriter, r *http.Request) {
	role := sessionFromCtx(r).Operator.Role
	if !domain.CanViewReports(role) {
		writeJSONError(w, http.StatusForbidden, "forbidden")
		return
	}
	rType := r.PathValue("type")
	if (rType == "tare" || rType == "tpag" || rType == "tpes" || rType == "tpla") && !domain.CanViewFinancialReports(role) {
		writeJSONError(w, http.StatusForbidden, "forbidden")
		return
	}
	prov := providerFromCtx(r)
	res, err := s.store.BuildReport(r.Context(), prov.ID, rType)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}
