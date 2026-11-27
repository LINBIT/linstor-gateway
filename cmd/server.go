package cmd

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"

	lclient "github.com/LINBIT/golinstor/client"
	"github.com/LINBIT/linstor-gateway/client"
	"github.com/LINBIT/linstor-gateway/pkg/rest"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func serverCommand() *cobra.Command {
	var addr string

	var serverCmd = &cobra.Command{
		Use:   "server",
		Short: "Starts a web server serving a REST API",
		Long: `Starts a web server serving a REST API
An up to date version of the REST-API documentation can be found here:
https://app.swaggerhub.com/apis-docs/Linstor/linstor-gateway

For example:
linstor-gateway server --addr=":8337"`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			controllers := viper.GetStringSlice("linstor.controllers")
			corsOrigins := viper.GetStringSlice("server.cors_allowed_origins")
			token, err := linstorToken()
			if err != nil {
				return err
			}

			// Always allow the LINSTOR GUI served by the configured controllers
			corsOrigins = append(corsOrigins, controllerOrigins(corsControllers(controllers))...)

			rest.ListenAndServe(addr, controllers, token, corsOrigins)
			return nil
		},
	}

	serverCmd.ResetCommands()
	defaultAddr := fmt.Sprintf(":%d", client.DefaultPort)
	serverCmd.Flags().StringVar(&addr, "addr", defaultAddr, "Host and port as defined by http.ListenAndServe()")
	serverCmd.Flags().StringSlice("controllers", nil, "List of LINSTOR controllers to try to connect to (default from $LS_CONTROLLERS, or localhost:3370)")
	viper.BindPFlag("linstor.controllers", serverCmd.Flags().Lookup("controllers"))
	serverCmd.Flags().String("token", "", "LINSTOR API token to authenticate with the LINSTOR controller")
	serverCmd.Flags().String("token-file", "", "Path to a file containing the LINSTOR API token")
	viper.BindPFlag("linstor.token", serverCmd.Flags().Lookup("token"))
	viper.BindPFlag("linstor.token_file", serverCmd.Flags().Lookup("token-file"))
	serverCmd.DisableAutoGenTag = true

	return serverCmd
}

// corsControllers returns the controllers to allow the LINSTOR GUI of. Like
// golinstor, it takes the configured controllers, or else those listed in
// $LS_CONTROLLERS.
func corsControllers(controllers []string) []string {
	if len(controllers) > 0 {
		return controllers
	}
	if env := os.Getenv(lclient.ControllerUrlEnv); env != "" {
		return strings.Split(env, ",")
	}
	return nil
}

// controllerOrigins returns the CORS origins of the LINSTOR GUI served by the
// given controllers. A controller is given the way golinstor accepts it: as a
// URL such as "https://10.0.0.1:3371", or as a host with an optional port.
//
// For every controller host, the origins are http://host:3370, https://host:3370
// and https://host:3371, plus the controller's own address if it names a port.
func controllerOrigins(controllers []string) []string {
	var origins []string
	add := func(scheme, host, port string) {
		hostPort := net.JoinHostPort(host, port)
		if scheme == "http" && port == "80" || scheme == "https" && port == "443" {
			// Browsers leave the default port out of the Origin header.
			hostPort = host
			if strings.Contains(host, ":") {
				hostPort = "[" + host + "]"
			}
		}
		origin := scheme + "://" + hostPort
		if !slices.Contains(origins, origin) {
			origins = append(origins, origin)
		}
	}

	for _, ctrl := range controllers {
		u, err := parseController(ctrl)
		if err != nil {
			log.Warnf("Not allowing CORS requests from the GUI of controller %q: %v", ctrl, err)
			continue
		}
		host := u.Hostname()
		add("http", host, "3370")
		add("https", host, "3370")
		add("https", host, "3371")

		port := u.Port()
		switch {
		case port == "":
		case u.Scheme == "":
			// Without a scheme, golinstor picks http or https from its
			// environment, so allow both.
			add("http", host, port)
			add("https", host, port)
		default:
			add(u.Scheme, host, port)
		}
	}
	return origins
}

// parseController parses a controller address like golinstor does. The
// scheme of the result is "http", "https", or "" if the address has none.
func parseController(ctrl string) (*url.URL, error) {
	if !strings.Contains(ctrl, "://") {
		ctrl = "linstor://" + ctrl
	}
	u, err := url.Parse(ctrl)
	if err != nil {
		return nil, err
	}
	switch u.Scheme {
	case "http", "https":
	case "linstor":
		u.Scheme = ""
	case "linstor+ssl":
		u.Scheme = "https"
	default:
		return nil, fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	if u.Hostname() == "" {
		return nil, fmt.Errorf("no host")
	}
	return u, nil
}
