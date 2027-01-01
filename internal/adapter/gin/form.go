package gin

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"

	"github.com/1111mp/nestix/route"
	"github.com/gin-gonic/gin"
)

// A form plan only contains explicitly tagged top-level fields. Read the body
// directly so URL queries and middleware's cached PostForm cannot supply values.
func (p *fieldPlan) bindBody(c *gin.Context, in any, limit int64) error {
	if p.form.typ != nil {
		switch c.ContentType() {
		case gin.MIMEPOSTForm:
			return p.bindForm(c, in, limit)
		case gin.MIMEJSON:
			if p.hasJSON {
				return bindJSONWithLimit(c, in, limit)
			}
		}
		return &route.Error{Status: 415, Code: "UNSUPPORTED_MEDIA_TYPE"}
	}
	if p.hasJSON {
		return bindJSONWithLimit(c, in, limit)
	}
	return nil
}

func readForm(c *gin.Context, limit int64) (url.Values, error) {
	if c.Request.Body == nil {
		return url.Values{}, nil
	}
	data, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, limit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, &route.Error{Status: 413, Code: "BODY_TOO_LARGE"}
		}
		return nil, &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
	}
	values, err := url.ParseQuery(string(data))
	if err != nil {
		return nil, &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
	}
	return values, nil
}

func (p *fieldPlan) bindForm(c *gin.Context, in any, limit int64) error {
	values, err := readForm(c, limit)
	if err != nil {
		return err
	}
	if err := p.form.bind(reflect.ValueOf(in).Elem(), values, "form"); err != nil {
		return &route.Error{Status: 400, Code: "INVALID_ARGUMENT"}
	}
	return nil
}
