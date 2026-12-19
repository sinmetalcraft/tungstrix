package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sinmetalcraft/tungstrix"
	"google.golang.org/adk/cmd/launcher"
	"google.golang.org/adk/cmd/launcher/adk"
	"google.golang.org/adk/cmd/launcher/console"
	"google.golang.org/adk/cmd/launcher/universal"
	weblauncher "google.golang.org/adk/cmd/launcher/web"
	"google.golang.org/adk/cmd/launcher/web/a2a"
	"google.golang.org/adk/cmd/launcher/web/api"
	"google.golang.org/adk/cmd/launcher/web/webui"
	"google.golang.org/adk/server/restapi/services"
	"google.golang.org/adk/session"
)

func main() {
	ctx := context.Background()

	root_agent, err := tungstrix.NewAgent(ctx)
	if err != nil {
		panic(err)
	}

	agentLoader, err := services.NewMultiAgentLoader(root_agent)
	if err != nil {
		log.Fatalf("failed to create agent loader: %v", err)
	}
	l := universal.NewLauncher(
		console.NewLauncher(),
		newStreamingWebLauncher(api.NewLauncher(), a2a.NewLauncher(), webui.NewLauncher()),
	)
	if err := l.Execute(ctx, &adk.Config{
		AgentLoader: agentLoader,
	}, os.Args[1:]); err != nil {
		log.Fatalf("run failed: %v\n\n%s", err, l.CommandLineSyntax())
	}
}

// streamingWebLauncher mirrors ADK's cmd/launcher/web launcher but disables
// http.Server.WriteTimeout (ADK v0.1.0 hardcodes 15s, which kills long-running
// SSE / Spanner tool responses mid-stream).
type streamingWebLauncher struct {
	flags              *flag.FlagSet
	port               int
	sublaunchers       []weblauncher.Sublauncher
	activeSublaunchers map[string]weblauncher.Sublauncher
}

func newStreamingWebLauncher(sublaunchers ...weblauncher.Sublauncher) launcher.SubLauncher {
	w := &streamingWebLauncher{
		flags:        flag.NewFlagSet("web", flag.ContinueOnError),
		sublaunchers: sublaunchers,
	}
	w.flags.IntVar(&w.port, "port", 8080, "Localhost port for the server")
	return w
}

func (w *streamingWebLauncher) Keyword() string { return "web" }

func (w *streamingWebLauncher) SimpleDescription() string {
	return "starts web server with additional sub-servers specified by sublaunchers (SSE-safe WriteTimeout)"
}

func (w *streamingWebLauncher) CommandLineSyntax() string {
	var b strings.Builder
	fmt.Fprintf(&b, "  -port int\n    \tLocalhost port for the server (default 8080)\n")
	fmt.Fprintf(&b, "  You may specify sublaunchers:\n")
	for _, l := range w.sublaunchers {
		fmt.Fprintf(&b, "    * %s - %s\n", l.Keyword(), l.SimpleDescription())
	}
	return b.String()
}

func (w *streamingWebLauncher) Parse(args []string) ([]string, error) {
	keyToSublauncher := make(map[string]weblauncher.Sublauncher, len(w.sublaunchers))
	for _, l := range w.sublaunchers {
		keyToSublauncher[l.Keyword()] = l
	}
	if err := w.flags.Parse(args); err != nil || !w.flags.Parsed() {
		return nil, fmt.Errorf("failed to parse web flags: %v", err)
	}
	restArgs := w.flags.Args()
	w.activeSublaunchers = make(map[string]weblauncher.Sublauncher)
	for len(restArgs) > 0 {
		keyword := restArgs[0]
		if _, ok := w.activeSublaunchers[keyword]; ok {
			return restArgs, fmt.Errorf("the keyword %q is specified more than once", keyword)
		}
		sub, ok := keyToSublauncher[keyword]
		if !ok {
			break
		}
		var err error
		restArgs, err = sub.Parse(restArgs[1:])
		if err != nil {
			return nil, fmt.Errorf("the %q launcher cannot parse arguments: %v", keyword, err)
		}
		w.activeSublaunchers[keyword] = sub
	}
	return restArgs, nil
}

func (w *streamingWebLauncher) Run(_ context.Context, config *adk.Config) error {
	if config.SessionService == nil {
		config.SessionService = session.InMemoryService()
	}
	if len(w.activeSublaunchers) == 0 {
		avail := make([]string, len(w.sublaunchers))
		for i, l := range w.sublaunchers {
			avail[i] = l.Keyword()
		}
		return fmt.Errorf("no active sublaunchers found - please specify them in the command line. Possible values: %v", avail)
	}

	router := weblauncher.BuildBaseRouter()
	for _, l := range w.activeSublaunchers {
		if err := l.SetupSubrouters(router, config); err != nil {
			return fmt.Errorf("%s subrouter setup failed: %v", l.Keyword(), err)
		}
	}

	webURL := fmt.Sprintf("http://localhost:%d", w.port)
	log.Printf("Web servers starts on %s (SSE WriteTimeout disabled)", webURL)
	for _, l := range w.activeSublaunchers {
		l.UserMessage(webURL, log.Println)
	}

	srv := http.Server{
		Addr:              fmt.Sprintf(":%d", w.port),
		ReadHeaderTimeout: 15 * time.Second,
		WriteTimeout:      0, // disabled for long-running SSE / tool-calling turns
		IdleTimeout:       120 * time.Second,
		Handler:           router,
	}
	if err := srv.ListenAndServe(); err != nil {
		return fmt.Errorf("server failed: %v", err)
	}
	return nil
}

func (w *streamingWebLauncher) Execute(ctx context.Context, config *adk.Config, args []string) error {
	rest, err := w.Parse(args)
	if err != nil {
		return fmt.Errorf("cannot parse args: %w", err)
	}
	if err := universal.ErrorOnUnparsedArgs(rest); err != nil {
		return fmt.Errorf("cannot parse all the arguments: %w", err)
	}
	return w.Run(ctx, config)
}
