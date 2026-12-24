package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// hostingWriteLimit bounds one change on the hosting server, with the pictures
// that go up before it.
const hostingWriteLimit = 5 * time.Minute

// hostingWriteContext outlives the page: a change that was asked for is not
// stopped half way because its reader went on to something else.
func hostingWriteContext(page context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(page), hostingWriteLimit)
}

// notifyLeftWrite tells of a change that failed after its page was left, where
// nothing else would. It reports whether there was something to tell.
func (a *app) notifyLeftWrite(title, what string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, forge.ErrPicturesNotAttached):
		title = "Created, but its pictures were not added"
	case errors.Is(err, forge.ErrBranchNotDeleted):
		title = "Merged, but the branch was not deleted"
	}
	a.notify("error", title, what+": "+safeError(err))
	return true
}

// unreadParts names the parts of a request that could not be read, and why.
func unreadParts(detail forge.Detail) string {
	var lines []string
	for _, part := range detail.Unread {
		lines = append(lines, tr(part.Part)+": "+safeError(part.Err))
	}
	return strings.Join(lines, "\n")
}

// unreadPartsText stays on the request's page while a part is missing, which
// would otherwise look as if there were none.
func (a *app) unreadPartsText() string {
	detail := a.changeRequests.detail
	if detail == nil || len(detail.Unread) == 0 {
		return ""
	}
	return tr("Part of this request could not be read.") + "\n" + unreadParts(*detail)
}

// notifyUnreadParts tells of the missing parts, once for the same reason: a
// token that may not read checks may not read those of the next request either.
func (a *app) notifyUnreadParts(item forge.ChangeRequest, detail forge.Detail) {
	reasons := unreadParts(detail)
	if reasons == "" || reasons == a.changeRequests.unreadTold {
		return
	}
	a.changeRequests.unreadTold = reasons
	a.notify("warning", "Part of the request could not be read", requestNumberText(item)+" "+item.Title+"\n"+reasons)
}
