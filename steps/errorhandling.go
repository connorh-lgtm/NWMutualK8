// Copyright (c) 2017 Northwestern Mutual.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
// THE SOFTWARE.

package steps

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/Sirupsen/logrus"
	"github.com/northwesternmutual/kanali/flow"
	"github.com/northwesternmutual/kanali/metrics"
	"github.com/northwesternmutual/kanali/spec"
	"github.com/northwesternmutual/kanali/tracer"
	"github.com/northwesternmutual/kanali/utils"
	"github.com/opentracing/opentracing-go"
)

type ErrorHandlingStep struct {
	Steps []flow.Step
}

func (step ErrorHandlingStep) GetName() string {
	return "Error Handling"
}

func (step ErrorHandlingStep) Do(ctx context.Context, proxy *spec.APIProxy, m *metrics.Metrics, w http.ResponseWriter, r *http.Request, resp *http.Response, trace opentracing.Span) error {
	
	for _, wrappedStep := range step.Steps {
		logrus.Debugf("executing step %s within error handler", wrappedStep.GetName())
		if err := wrappedStep.Do(ctx, proxy, m, w, r, resp, trace); err != nil {
			step.handleError(err, m, w, r, trace)
			return nil
		}
	}
	
	return nil
}

func (step ErrorHandlingStep) handleError(err error, m *metrics.Metrics, w http.ResponseWriter, r *http.Request, trace opentracing.Span) {
	
	trace.SetTag(tracer.Error, true)
	trace.LogKV(
		"event", "error",
		"error.message", err.Error(),
	)
	
	w.Header().Set("Content-Type", "application/json")
	
	switch e := err.(type) {
	case utils.Error:
		step.handleStatusError(e, m, w, r, trace)
	default:
		step.handleUnknownError(err, m, w, r, trace)
	}
}

func (step ErrorHandlingStep) handleStatusError(e utils.Error, m *metrics.Metrics, w http.ResponseWriter, r *http.Request, trace opentracing.Span) {
	
	trace.SetTag(tracer.HTTPResponseStatusCode, e.Status())
	
	logrus.WithFields(logrus.Fields{
		"method": r.Method,
		"uri":    utils.ComputeURLPath(r.URL),
	}).Error(e.Error())
	
	m.Add(metrics.Metric{Name: "http_response_code", Value: strconv.Itoa(e.Status()), Index: true})
	
	errStatus, err := json.Marshal(utils.JSONErr{Code: e.Status(), Msg: e.Error()})
	if err != nil {
		logrus.Warnf("could not marshal request headers into JSON - tracing data maybe not be as expected")
	} else {
		trace.SetTag(tracer.HTTPResponseBody, string(errStatus))
	}
	
	w.WriteHeader(e.Status())
	
	if err := json.NewEncoder(w).Encode(utils.JSONErr{Code: e.Status(), Msg: e.Error()}); err != nil {
		logrus.Fatal(err.Error())
	}
}

func (step ErrorHandlingStep) handleUnknownError(err error, m *metrics.Metrics, w http.ResponseWriter, r *http.Request, trace opentracing.Span) {
	
	trace.SetTag(tracer.HTTPResponseStatusCode, http.StatusInternalServerError)
	
	logrus.WithFields(logrus.Fields{
		"method": r.Method,
		"uri":    utils.ComputeURLPath(r.URL),
	}).Error("unknown error")
	
	m.Add(metrics.Metric{Name: "http_response_code", Value: strconv.Itoa(http.StatusInternalServerError), Index: true})
	
	errStatus, err := json.Marshal(utils.JSONErr{Code: http.StatusInternalServerError, Msg: "unknown error"})
	if err != nil {
		logrus.Warnf("could not marshal request headers into JSON - tracing data maybe not be as expected")
	} else {
		trace.SetTag(tracer.HTTPResponseBody, string(errStatus))
	}
	
	w.WriteHeader(http.StatusInternalServerError)
	
	if err := json.NewEncoder(w).Encode(utils.JSONErr{Code: http.StatusInternalServerError, Msg: "unknown error"}); err != nil {
		logrus.Fatal(err.Error())
	}
}
