package app

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/aichat"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// The services whose models the AI chat talks to. The settings keep where they
// are and which models to offer; the keys are in the system keychain alone.

// aiService is one of them.
type aiService struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Format  aichat.Format `json:"format"`
	Address string        `json:"address"`
	// Key says that the keychain has one.
	Key    bool      `json:"key,omitempty"`
	Models []aiModel `json:"models"`
}

type aiModel struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Context is how many tokens it reads and Output how many it writes, 0 when
	// not known.
	Context int `json:"context,omitempty"`
	Output  int `json:"output,omitempty"`
	// Tested is what the last test found, "" for none.
	Tested string `json:"tested,omitempty"`
}

const (
	aiWithTools = "tools"
	aiChatOnly  = "chat"

	leastAIChats, mostAIChats, usualAIChats  = 5, 100, 30
	leastAIAtOnce, mostAIAtOnce, usualAtOnce = 1, 10, 4

	aiListTime = 30 * time.Second
	aiTryTime  = 90 * time.Second
)

// aiPreset fills the form for a service that many use.
type aiPreset struct {
	name    string
	format  aichat.Format
	address string
}

var aiPresets = []aiPreset{
	{"Anthropic", aichat.Anthropic, "https://api.anthropic.com"},
	{"OpenAI", aichat.OpenAI, "https://api.openai.com/v1"},
	{"OpenRouter", aichat.OpenAI, "https://openrouter.ai/api/v1"},
	{"DeepSeek", aichat.OpenAI, "https://api.deepseek.com"},
	{"Ollama", aichat.OpenAI, "http://localhost:11434"},
}

var aiFormats = []aichat.Format{aichat.Anthropic, aichat.OpenAI}

func (service aiService) model(id string) (aiModel, bool) {
	at := slices.IndexFunc(service.Models, func(model aiModel) bool { return model.ID == id })
	if at < 0 {
		return aiModel{}, false
	}
	return service.Models[at], true
}

func (m aiModel) title() string { return cmp.Or(m.Name, m.ID) }

// host is where it is, as the list shows it.
func (service aiService) host() string {
	address, err := url.Parse(service.Address)
	if err != nil {
		return service.Address
	}
	return address.Host
}

// local says that it runs on this computer.
func (service aiService) local() bool {
	return strings.HasPrefix(service.Address, "http://") && !aichat.Exposed(service.Address)
}

// aiTarget is where questions go, as an empty chat tells it.
type aiTarget struct {
	Name, Host     string
	Local, Exposed bool
}

func (service aiService) target() aiTarget {
	return aiTarget{Name: service.Name, Host: service.host(), Local: service.local(), Exposed: aichat.Exposed(service.Address)}
}

// aiModelRef names a model of a service in the settings.
func aiModelRef(service, model string) string { return service + "/" + model }

// aiModelOf finds the model that a reference names.
func aiModelOf(services []aiService, ref string) (aiService, aiModel, bool) {
	id, name, _ := strings.Cut(ref, "/")
	at := slices.IndexFunc(services, func(service aiService) bool { return service.ID == id })
	if at < 0 {
		return aiService{}, aiModel{}, false
	}
	model, ok := services[at].model(name)
	return services[at], model, ok
}

// normalizeAISettings leaves out what cannot be used, and picks another model
// where the default one is gone.
func normalizeAISettings(settings *appSettings) {
	var kept []aiService
	seen := map[string]bool{}
	for _, service := range settings.AIServices {
		if !aiServiceID.MatchString(service.ID) || seen[service.ID] || aichat.CheckBase(service.Address) != nil || !slices.Contains(aiFormats, service.Format) {
			continue
		}
		seen[service.ID] = true
		service.Models = slices.DeleteFunc(slices.Clone(service.Models), func(model aiModel) bool { return model.ID == "" })
		kept = append(kept, service)
	}
	settings.AIServices = kept
	if _, _, ok := aiModelOf(kept, settings.AIModel); !ok {
		settings.AIModel = ""
		for _, service := range kept {
			if len(service.Models) > 0 {
				settings.AIModel = aiModelRef(service.ID, service.Models[0].ID)
				break
			}
		}
	}
}

var aiServiceID = regexp.MustCompile(`^[A-Za-z0-9]{8,64}$`)

func aiChatLimit(settings appSettings) int {
	return clampAI(settings.AIChats, leastAIChats, mostAIChats, usualAIChats)
}

func aiAnswerLimit(settings appSettings) int {
	return clampAI(settings.AIAtOnce, leastAIAtOnce, mostAIAtOnce, usualAtOnce)
}

func clampAI(value, least, most, usual int) int {
	if value == 0 {
		return usual
	}
	return min(max(value, least), most)
}

func aiKeyRef(service string) sshworkspace.SecretRef {
	return sshworkspace.SecretRef("ai/" + service + "/key")
}

var (
	errAIKeyUnread = errors.New("the keychain cannot be read")
	errAIKeyGone   = errors.New("the key is not in the keychain")
)

// readAIKey is the key of a service, for the server it was entered for: another
// address in the settings, whoever wrote it there, does not get it. It can wait
// for the user to answer the system's question.
func readAIKey(store sshworkspace.SecretStore, service, address string) (string, error) {
	kept, found, err := store.Get(aiKeyRef(service))
	if err != nil {
		return "", errAIKeyUnread
	}
	origin, key, _ := strings.Cut(kept, "\n")
	if !found || key == "" || origin == "" || origin != aichat.Origin(address) {
		return "", errAIKeyGone
	}
	return key, nil
}

// aiKeyInMemory says that a service's key is kept for this run alone.
func (a *app) aiKeyInMemory(service string) bool {
	mutex, values := a.sshSessionSecretState()
	mutex.RLock()
	defer mutex.RUnlock()
	return (*values)[string(aiKeyRef(service))] != ""
}

// clearAIKeys forgets the keys of all services.
func (a *app) clearAIKeys() {
	for _, service := range a.settings.AIServices {
		a.forgetAIKey(service)
	}
}

// forgetAIKey takes a key out of the keychain, and says so when it stays there.
func (a *app) forgetAIKey(service aiService) {
	if !service.Key && !a.aiKeyInMemory(service.ID) {
		return
	}
	store := a.sshSecrets()
	safego.Go(func() {
		if err := store.Delete(aiKeyRef(service.ID)); err != nil && service.Key {
			a.update(func() {
				a.notify("error", "The API key is still in the keychain", trf("The system keychain did not remove the key of %s. Remove it there yourself.", service.Name))
				a.changed()
			})
		}
	})
}

// aiDraftModel is a model in the form.
type aiDraftModel struct {
	aiModel
	on bool
	// room is its context length as written.
	room string
}

// aiDraft is the form of a service. What is typed into it is not in force, and
// the key in it is nowhere else, until it is saved.
type aiDraft struct {
	// saved is the service being changed, without an ID for a new one.
	saved                   aiService
	name, address, key      string
	format                  aichat.Format
	replacing, dropKey      bool
	models                  []*aiDraftModel
	filter, added           string
	adding                  bool
	listing, trying, saving bool
	// tried is the model that a test is for, "" for the first chosen one.
	tried  string
	report *aichat.Report
	// noKey says that the report was made without one.
	noKey             bool
	listErr, tryErr   string
	err               string
	stopList, stopTry context.CancelFunc
	// listRun and tryRun change with each start and stop, so that an answer
	// that comes too late is known.
	listRun, tryRun int
	began           string
}

func (a *app) openAIService(id string) {
	// A new one is of no known service, and most others speak as OpenAI does.
	draft := &aiDraft{format: aichat.OpenAI}
	at := slices.IndexFunc(a.settings.AIServices, func(service aiService) bool { return service.ID == id })
	if at >= 0 {
		service := a.settings.AIServices[at]
		draft.saved, draft.name, draft.address, draft.format = service, service.Name, service.Address, service.Format
		for _, model := range service.Models {
			draft.models = append(draft.models, &aiDraftModel{model, true, aiRoom(model.Context)})
		}
	}
	draft.began = draft.written()
	a.settingsUI.ai = draft
}

// written is all that the user can change in the form, to tell whether they did.
func (d *aiDraft) written() string {
	text := fmt.Sprintf("%q %q %q %q %v", d.name, d.address, d.key, d.format, d.dropKey)
	for _, model := range d.chosen() {
		text += fmt.Sprintf(" %q %q", model.ID, model.room)
	}
	return text
}

func (d *aiDraft) stop() {
	d.stopListing()
	d.stopTrying()
}

func (d *aiDraft) stopListing() {
	if d.stopList != nil {
		d.stopList()
	}
	d.stopList, d.listing = nil, false
	d.listRun++
}

func (d *aiDraft) stopTrying() {
	if d.stopTry != nil {
		d.stopTry()
	}
	d.stopTry, d.trying = nil, false
	d.tryRun++
}

// touched ends what runs for the old address or key, and what it found.
func (d *aiDraft) touched() {
	d.stop()
	d.report, d.listErr, d.tryErr, d.err = nil, "", "", ""
	for _, model := range d.models {
		model.Tested = ""
	}
}

func (d *aiDraft) usePreset(preset aiPreset) {
	known := slices.ContainsFunc(aiPresets, func(one aiPreset) bool { return one.name == d.name })
	if d.name == "" || known {
		d.name = preset.name
	}
	if d.format == preset.format && d.address == preset.address {
		return
	}
	d.format, d.address = preset.format, preset.address
	d.models = nil
	d.touched()
}

// preset is the one that the form agrees with, -1 for none.
func (d *aiDraft) preset() int {
	return slices.IndexFunc(aiPresets, func(one aiPreset) bool {
		return one.format == d.format && aichat.Origin(one.address) == aichat.Origin(d.address)
	})
}

func (d *aiDraft) chosen() []*aiDraftModel {
	var chosen []*aiDraftModel
	for _, model := range d.models {
		if model.on {
			chosen = append(chosen, model)
		}
	}
	return chosen
}

// aiModelsShown is how many models the form lists before it asks for a search.
const aiModelsShown = 40

// shown are the models to list: those chosen first, then those searched for.
func (d *aiDraft) shown() (shown []*aiDraftModel, more int) {
	words := strings.Fields(strings.ToLower(d.filter))
	for _, model := range d.models {
		text := strings.ToLower(model.ID + " " + model.Name)
		if !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(text, word) }) {
			shown = append(shown, model)
		}
	}
	if len(shown) > aiModelsShown {
		more = len(shown) - aiModelsShown
		shown = shown[:aiModelsShown]
	}
	return shown, more
}

// serverChanged says that the kept key is for another server than the one now
// written.
func (d *aiDraft) serverChanged() bool {
	return aichat.Origin(d.address) != aichat.Origin(d.saved.Address)
}

// client is what the form describes. Its key is read by the function, off the
// main thread.
func (a *app) aiDraftClient(d *aiDraft) (aichat.Client, func() (string, error)) {
	client := aichat.Client{Format: d.format, Base: strings.TrimSpace(d.address)}
	typed, store, saved := strings.TrimSpace(d.key), a.sshSecrets(), d.saved
	keeps := saved.ID != "" && !d.dropKey && !d.serverChanged() && (saved.Key || a.aiKeyInMemory(saved.ID))
	return client, func() (string, error) {
		if typed != "" || !keeps {
			return typed, nil
		}
		return readAIKey(store, saved.ID, client.Base)
	}
}

// listAIModels asks the server for its models. Those chosen stay so, whether it
// has them or not.
func (a *app) listAIModels(d *aiDraft) {
	if d.listing || d.saving {
		return
	}
	if err := aichat.CheckBase(d.address); err != nil {
		d.listErr = a.aiError(err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), aiListTime)
	d.listing, d.listErr, d.stopList = true, "", cancel
	client, key := a.aiDraftClient(d)
	run := d.listRun
	safego.Go(func() {
		defer cancel()
		var models []aichat.Model
		var err error
		if client.Key, err = key(); err == nil {
			models, err = client.Models(ctx)
		}
		a.update(func() {
			if d.listRun != run {
				return
			}
			d.stopListing()
			switch {
			case err != nil:
				d.listErr = a.aiError(err)
			case len(models) == 0:
				d.listErr = tr("The server lists no models. Add the name of one by hand.")
			default:
				d.take(models)
			}
			a.changed()
		})
	})
}

func (d *aiDraft) take(models []aichat.Model) {
	list := d.chosen()
	for _, model := range models {
		at := slices.IndexFunc(list, func(one *aiDraftModel) bool { return one.ID == model.ID })
		if at < 0 {
			list = append(list, &aiDraftModel{aiModel{ID: model.ID, Name: model.Name, Context: model.Context, Output: model.Output}, false, aiRoom(model.Context)})
			continue
		}
		list[at].Name, list[at].Output = cmp.Or(model.Name, list[at].Name), cmp.Or(model.Output, list[at].Output)
		if strings.TrimSpace(list[at].room) == "" {
			list[at].room = aiRoom(model.Context)
		}
	}
	d.models = list
	if len(models) == 1 {
		list[len(list)-1].on = true
	}
}

// addAIModel adds the model whose name was typed.
func (d *aiDraft) addAIModel() {
	id := strings.TrimSpace(d.added)
	if id == "" {
		return
	}
	at := slices.IndexFunc(d.models, func(one *aiDraftModel) bool { return one.ID == id })
	if at < 0 {
		d.models = slices.Insert(d.models, len(d.chosen()), &aiDraftModel{aiModel: aiModel{ID: id}})
		at = slices.IndexFunc(d.models, func(one *aiDraftModel) bool { return one.ID == id })
	}
	d.models[at].on = true
	d.added, d.adding, d.err, d.filter = "", false, "", ""
}

// target is the model that a test is for.
func (d *aiDraft) target() *aiDraftModel {
	chosen := d.chosen()
	if len(chosen) == 0 {
		return nil
	}
	if at := slices.IndexFunc(chosen, func(one *aiDraftModel) bool { return one.ID == d.tried }); at >= 0 {
		return chosen[at]
	}
	return chosen[0]
}

// tryAIModel sends the model a short question, which uses a few tokens.
func (a *app) tryAIModel(d *aiDraft) {
	model := d.target()
	if d.trying || d.saving {
		return
	}
	d.report, d.tryErr = nil, ""
	if err := aichat.CheckBase(d.address); err != nil {
		d.tryErr = a.aiError(err)
		return
	}
	if model == nil {
		d.tryErr = tr("Choose a model first.")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), aiTryTime)
	d.trying, d.stopTry = true, cancel
	client, key := a.aiDraftClient(d)
	run := d.tryRun
	safego.Go(func() {
		defer cancel()
		var report aichat.Report
		var err error
		if client.Key, err = key(); err == nil {
			report = client.Try(ctx, model.ID)
		}
		a.update(func() {
			if d.tryRun != run {
				return
			}
			d.stopTrying()
			if err != nil {
				d.tryErr = a.aiError(err)
				a.changed()
				return
			}
			d.report, d.noKey = &report, client.Key == ""
			model.Tested = ""
			switch {
			case report.Tools == aichat.Good:
				model.Tested = aiWithTools
			case report.Usable():
				model.Tested = aiChatOnly
				d.tryErr = tr("This model cannot call tools. You can chat with it, but it cannot look anything up in your repositories.")
			case report.Err != nil:
				d.tryErr = a.aiError(report.Err)
			}
			a.changed()
		})
	})
}

// aiError tells what went wrong, in the user's language where the words are the
// app's own.
func (a *app) aiError(err error) string {
	var own aichat.Problem
	var said *aichat.APIError
	switch {
	case errors.As(err, &own):
		return tr(string(own))
	case errors.Is(err, context.DeadlineExceeded):
		return tr("The server did not answer in time.")
	case errors.Is(err, errAIKeyUnread):
		return tr("The system keychain is unavailable. Unlock it, or enter the key again.")
	case errors.Is(err, errAIKeyGone):
		return tr("The keychain has no key for this server. Enter it again.")
	case errors.As(err, &said) && said.Status >= 300 && said.Status < 400:
		return tr(string(aichat.SentElsewhere))
	}
	return safeError(err)
}

// aiRoom writes a context length shortly where that loses nothing.
func aiRoom(tokens int) string {
	switch {
	case tokens <= 0:
		return ""
	case tokens%1_000_000 == 0:
		return strconv.Itoa(tokens/1_000_000) + "M"
	case tokens%1000 == 0:
		return strconv.Itoa(tokens/1000) + "K"
	}
	return strconv.Itoa(tokens)
}

// parseAIRoom reads 128K, 1M or 131072, and "" as not known.
func parseAIRoom(text string) (int, bool) {
	text = strings.ToUpper(strings.NewReplacer(" ", "", ",", "").Replace(text))
	if text == "" {
		return 0, true
	}
	unit := 1.0
	if number, ok := strings.CutSuffix(text, "K"); ok {
		text, unit = number, 1000
	} else if number, ok := strings.CutSuffix(text, "M"); ok {
		text, unit = number, 1_000_000
	}
	value, err := strconv.ParseFloat(text, 64)
	value = math.Round(value * unit)
	if err != nil || !(value >= 1000 && value <= 100_000_000) {
		return 0, false
	}
	return int(value), true
}

// draftAIService is the service that the form describes, or what is missing.
func (a *app) draftAIService(d *aiDraft) (aiService, string) {
	service := aiService{ID: d.saved.ID, Name: strings.TrimSpace(d.name), Format: d.format, Address: strings.TrimSpace(d.address)}
	if err := aichat.CheckBase(service.Address); err != nil {
		return service, a.aiError(err)
	}
	service.Name = cmp.Or(service.Name, service.host())
	if key := strings.TrimSpace(d.key); strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return service, tr(string(aichat.OddKey))
	}
	for _, model := range d.chosen() {
		room, ok := parseAIRoom(model.room)
		if !ok {
			return service, trf("The context length of %s is not a number of tokens, such as 128K.", model.ID)
		}
		kept := model.aiModel
		kept.Context = room
		service.Models = append(service.Models, kept)
	}
	if len(service.Models) == 0 {
		return service, tr("Choose at least one model.")
	}
	return service, ""
}

// saveAIService keeps the key first and the service after it, and puts the old
// key back when the settings cannot be written.
func (a *app) saveAIService(d *aiDraft) {
	if d.saving {
		return
	}
	service, missing := a.draftAIService(d)
	if d.err = missing; missing != "" {
		return
	}
	d.stop()
	key := strings.TrimSpace(d.key)
	if service.ID == "" {
		service.ID = rand.Text()
	}
	if key == "" {
		drop := d.dropKey || d.serverChanged()
		service.Key = d.saved.Key && !drop
		if err := a.putAIService(service); err != nil {
			d.err = trf("Nothing was saved: %s", safeError(err))
			return
		}
		if drop && d.saved.ID != "" {
			a.forgetAIKey(d.saved)
		}
		a.settingsUI.ai = nil
		return
	}
	d.saving = true
	store, ref := a.sshSecrets(), aiKeyRef(service.ID)
	safego.Go(func() {
		before, had, _ := store.Get(ref)
		// The store keeps it for this run where the keychain does not take it.
		kept := store.Set(ref, aichat.Origin(service.Address)+"\n"+key) == nil
		a.update(func() {
			d.saving = false
			service.Key = kept
			if err := a.putAIService(service); err != nil {
				safego.Go(func() {
					if had {
						_ = store.Set(ref, before)
					} else {
						_ = store.Delete(ref)
					}
				})
				d.err = trf("Nothing was saved: %s", safeError(err))
				a.changed()
				return
			}
			if !kept {
				a.notify("warning", "The API key is kept until you quit", tr("The system keychain is unavailable, and lazygitGo writes no key into a file. Enter it again next time."))
			}
			if a.settingsUI.ai == d {
				a.settingsUI.ai = nil
			}
			a.changed()
		})
	})
}

// putAIService puts a service in force once it is in the settings file.
func (a *app) putAIService(service aiService) error {
	services := slices.Clone(a.settings.AIServices)
	if at := slices.IndexFunc(services, func(one aiService) bool { return one.ID == service.ID }); at >= 0 {
		services[at] = service
	} else {
		services = append(services, service)
	}
	return a.setAIServices(services)
}

func (a *app) setAIServices(services []aiService) error {
	next := a.settings
	next.AIServices = services
	normalizeAISettings(&next)
	if err := saveAppSettings(a.dataDir(), next); err != nil {
		return err
	}
	a.settings = next
	a.settingsChanged()
	return nil
}

func (a *app) askDeleteAIService(service aiService) {
	a.askConfirm(confirmRequest{
		title:        "Delete AI service",
		message:      trf("Delete %s?", service.Name),
		detail:       tr("Its API key is removed from the system keychain too."),
		confirmLabel: "Delete",
		destructive:  true,
		run: func() {
			services := slices.DeleteFunc(slices.Clone(a.settings.AIServices), func(one aiService) bool { return one.ID == service.ID })
			if err := a.setAIServices(services); err != nil {
				a.notify("error", "The service was not deleted", safeError(err))
				return
			}
			a.forgetAIKey(service)
		},
	})
}

// leaveAIService closes the form, and asks before it drops what was
// written.
func (a *app) leaveAIService() {
	d := a.settingsUI.ai
	if d == nil || d.saving {
		return
	}
	leave := func() {
		d.stop()
		if a.settingsUI.ai == d {
			a.settingsUI.ai = nil
		}
	}
	if d.written() == d.began {
		leave()
		return
	}
	a.askConfirm(confirmRequest{title: "Leave without saving", message: tr("What you changed in this service is not saved."), confirmLabel: "Leave", destructive: true, run: leave})
}
