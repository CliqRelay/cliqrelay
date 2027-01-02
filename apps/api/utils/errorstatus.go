package utils

import (
	"context"
	"errors"
	"net/http"

	"github.com/CliqRelay/cliqrelay/constants"
)

const statusClientClosedRequest = 499

func ErrorStatus(err error) int {
	switch {
	case errors.Is(err, context.Canceled):
		return statusClientClosedRequest
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout
	case errors.Is(err, constants.ErrUnauthorized):
		return http.StatusUnauthorized
	case errors.Is(err, constants.ErrInvalidGuideID),
		errors.Is(err, constants.ErrInvalidStepID),
		errors.Is(err, constants.ErrInvalidMediaAssetID),
		errors.Is(err, constants.ErrInvalidFileSize),
		errors.Is(err, constants.ErrInvalidRedaction):
		return http.StatusBadRequest
	case errors.Is(err, constants.ErrOrganizationNotFound),
		errors.Is(err, constants.ErrOrganizationMemberNotFound),
		errors.Is(err, constants.ErrTeamNotFound),
		errors.Is(err, constants.ErrStepNotFound),
		errors.Is(err, constants.ErrMediaAssetNotFound),
		errors.Is(err, constants.ErrGuideNotFound):
		return http.StatusNotFound
	case errors.Is(err, constants.ErrRedactionUnsupported):
		return http.StatusUnprocessableEntity
	case errors.Is(err, constants.ErrTeamAccessDenied),
		errors.Is(err, constants.ErrGuideAccessDenied),
		errors.Is(err, constants.ErrGuideCreateDenied),
		errors.Is(err, constants.ErrGuideEditDenied),
		errors.Is(err, constants.ErrGuideReadDenied),
		errors.Is(err, constants.ErrGuideDeleteDenied),
		errors.Is(err, constants.ErrGuideNotOwnedByUser),
		errors.Is(err, constants.ErrCannotSetGuideToPrivate),
		errors.Is(err, constants.ErrOrganizationAccessDenied):
		return http.StatusForbidden
	case errors.Is(err, constants.ErrClientIDConflict),
		errors.Is(err, constants.ErrGuideDeleted):
		return http.StatusConflict
	case errors.Is(err, constants.ErrAISummarizationNotConfigured):
		return http.StatusServiceUnavailable
	case errors.Is(err, constants.ErrAISummarizationFailed):
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}
