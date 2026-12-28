package main

import (
	"crypto/rand"
	"flag"
	"fmt"
	"io/ioutil"
	"log"
	"math/big"
	"net"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"

	"github.com/sevlyar/go-daemon"
)

type fdReader int

func (fd fdReader) Read(p []byte) (n int, err error) {
	return syscall.Read(int(fd), p)
}

var cpuprofile = flag.String("cpuprofile", "", "write cpu profile to file")
var writeLogs = flag.Bool("log", false, "write logs to ./logs.txt")

var threemuxDir string

const BUG_REPORT_URL = "https://github.com/aaronjanse/3mux/issues"

func init() {
	tmp := os.Getenv("TMPDIR")
	if tmp == "" {
		tmp = "/tmp"
	}

	threemuxDir = path.Join(tmp, "3mux")
	os.MkdirAll(threemuxDir, 0700)
}

func main() {
	flag.Parse()

	parentSessionID := os.Getenv("THREEMUX")

	if len(os.Args) < 2 {
		if parentSessionID != "" {
			namePath := path.Join(threemuxDir, parentSessionID, "name")
			thisName, _ := ioutil.ReadFile(namePath)
			fmt.Printf("You're in session `%s`\n", string(thisName))
			var choice string
			for choice != "y" && choice != "n" {
				fmt.Print("Would you like to detach? [Y/n] ")
				fmt.Scanf("%s", &choice)
				choice = strings.TrimSpace(strings.ToLower(choice))
				if choice == "" {
					choice = "y"
				}
			}
			if choice == "y" {
				detach(parentSessionID)
				os.Exit(0)
			}
			os.Exit(1)
		}

		name, err := lowestFreeSessionName()
		if err != nil {
			fmt.Println("Failed to choose a session name:", err)
			os.Exit(1)
		}
		os.Args = []string{os.Args[0], "new", name}
	}

	switch os.Args[1] {
	case "new-server-internal-only":
		if len(os.Args) < 3 {
			fmt.Println("Missing `name` argument.")
			os.Exit(1)
		}
		sessionName := os.Args[2]

		daemonContext := &daemon.Context{
			Args: []string{
				os.Args[0],
				"new-server-internal-only",
				sessionName,
			},
		}
		defer daemonContext.Release()

		sessionInfo, found, err := findSession(sessionName)
		if !found || err != nil {
			fmt.Println("We couldn't find the session we're supposed to serve, so we couldn't even setup proper logging. Exiting.")
			os.Exit(1)
		}

		logsPath := path.Join(sessionInfo.path, "logs-server.txt")
		f, err := os.OpenFile(logsPath, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0600)
		if err != nil {
			fmt.Printf("While initializing server logging, error opening file: %v", err)
			os.Exit(1)
		}
		defer f.Close()
		log.SetOutput(f)

		child, err := daemonContext.Reborn()
		if err != nil {
			log.Println("Error occured while serving session daemon:", err)
			os.Exit(1)
		}
		if child != nil {
			log.Println("Encountered 'unreachable' state with server-client mismatch. Args:", os.Args)
			os.Exit(1)
		}

		err = serve(sessionInfo)
		if err == nil {
			log.Println("Exiting cleanly...")
			err := os.RemoveAll(sessionInfo.path)
			if err != nil {
				log.Printf("Failed to remove metadata directory `%s`: %s\n", sessionInfo.path, err)
				log.Printf("It can be removed manually with `rm -rf %s`, although the above error "+
					"message is likely relevant.", sessionInfo.path)
				os.Exit(1)
			}
		} else {
			log.Println(err)
			os.Exit(1)
		}
	case "new":
		if parentSessionID != "" {
			refuseNesting()
		}
		var sessionName string
		switch len(os.Args) {
		case 2:
			name, err := lowestFreeSessionName()
			if err != nil {
				fmt.Println("Failed to choose a session name:", err)
				os.Exit(1)
			}
			sessionName = name
		case 3:
			sessionName = os.Args[2]
		default:
			fmt.Println("Usage: 3mux new [name]")
			os.Exit(1)
		}

		_, found, err := findSession(sessionName)
		if err != nil {
			fmt.Println("Error while querying sessions:", err)
			os.Exit(1)
		}
		if found {
			fmt.Println("Session with this name already exists:", sessionName)
			os.Exit(1)
		}

		initializeSession(sessionName)

		daemonContext := &daemon.Context{
			Args: []string{
				os.Args[0],
				"new-server-internal-only",
				sessionName,
			},
		}
		child, err := daemonContext.Reborn()
		if err != nil {
			fmt.Println("Error occured while spawning session daemon:", err)
			os.Exit(1)
		}
		if child == nil {
			fmt.Println("Encountered 'unreachable' state with server-client mismatch. Args:", os.Args)
			os.Exit(1)
		}

		os.Args = []string{os.Args[0], "attach", sessionName}
		fallthrough
	case "attach":
		if parentSessionID != "" {
			refuseNesting()
		}
		if len(os.Args) != 3 {
			fmt.Println("Usage: 3mux attach <name>")
			os.Exit(1)
		}
		sessionName := os.Args[2]
		sessionInfo, found, err := findSession(sessionName)
		if err != nil {
			fmt.Println("Error while querying sessions:", err)
			os.Exit(1)
		}
		if !found {
			fmt.Println("Failed to find session with name:", sessionName)
			os.Exit(1)
		}
		err = attach(sessionInfo)
		if err != nil {
			fmt.Println(err)
			fmt.Println("See server-side logs at", path.Join(sessionInfo.path, "logs-server.txt"))
			fmt.Printf("To manually kill this session, run `3mux kill %s`\n", sessionName)
			os.Exit(1)
		}
	case "rename":
		if len(os.Args) != 4 {
			fmt.Println("Usage: 3mux rename <old> <new>")
			os.Exit(1)
		}
		if err := renameSession(os.Args[2], os.Args[3]); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	case "kill":
		if len(os.Args) != 3 {
			fmt.Println("Usage: 3mux kill <name>")
			os.Exit(1)
		}
		sessionName := os.Args[2]
		sessionInfo, found, err := findSession(sessionName)
		if err != nil {
			fmt.Println("Error while querying sessions:", err)
			os.Exit(1)
		}
		if !found {
			fmt.Println("Failed to find session with name:", sessionName)
			os.Exit(1)
		}

		_, err = net.Dial("unix", sessionInfo.killServerPath)
		if err != nil {
			fmt.Println("Killing the server failed. Maybe one isn't running?")
			os.Exit(1)
		}

		err = os.RemoveAll(sessionInfo.path)
		if err != nil {
			fmt.Printf("Failed to remove metadata directory `%s`: %s\n\n", sessionInfo.path, err)
			fmt.Println("To create a new session with this name:")
			fmt.Println("1. Ensure there are no unwanted 3mux processes running")
			fmt.Printf("2. Run `rm -rf %s`\n\n", sessionInfo.path)
			fmt.Printf("Please also report this to %s\n", BUG_REPORT_URL)
			os.Exit(1)
		}
		fmt.Println("Session successfully killed.")
	case "ls", "ps":
		children, err := ioutil.ReadDir(threemuxDir)
		if err != nil {
			panic(err)
		}
		fmt.Println("Sessions:")
		for _, child := range children {
			namePath := path.Join(threemuxDir, child.Name(), "name")
			thisName, _ := ioutil.ReadFile(namePath)
			fmt.Printf("- %s\n", string(thisName))
		}
	case "detach":
		if parentSessionID == "" {
			fmt.Println("Must be within session to detach")
			os.Exit(1)
		}
		detach(parentSessionID)
	default:
		fmt.Print(helpText)
		os.Exit(1)
	}
}

type SessionInfo struct {
	name           string
	uuid           string
	path           string
	fdPath         string
	killClientPath string
	killServerPath string
	detachPath     string
	resizePath     string
	renamePath     string
	logsPath       string
}

func detach(parentSessionID string) {
	net.Dial("unix", elaborateSessionInfo("", parentSessionID).detachPath)
}

func elaborateSessionInfo(name string, uuid string) *SessionInfo {
	dirPath := path.Join(threemuxDir, uuid)
	return &SessionInfo{
		name:           name,
		uuid:           uuid,
		path:           dirPath,
		fdPath:         path.Join(dirPath, "fd.sock"),
		killClientPath: path.Join(dirPath, "kill-client.sock"),
		killServerPath: path.Join(dirPath, "kill-server.sock"),
		detachPath:     path.Join(dirPath, "detach-server.sock"),
		resizePath:     path.Join(dirPath, "resize.sock"),
		renamePath:     path.Join(dirPath, "rename.sock"),
		logsPath:       path.Join(dirPath, "logs-server.txt"),
	}
}

func initializeSession(sessionName string) *SessionInfo {
	sessionUUID, err := randomIdentifier()
	if err != nil {
		fmt.Println("Session creation failed. Error while generating session UUID:", err)
		fmt.Printf("Please report this to %s\n", BUG_REPORT_URL)
		os.Exit(1)
	}

	sessionPath := path.Join(threemuxDir, sessionUUID)

	err = os.Mkdir(sessionPath, 0700)
	if err != nil {
		fmt.Println("Session creation failed. Error while creating session data directory:", err)
		fmt.Printf("Please report this to %s\n", BUG_REPORT_URL)
		os.Exit(1)
	}

	nameFilePath := path.Join(sessionPath, "name")
	err = ioutil.WriteFile(nameFilePath, []byte(sessionName), 0600)
	if err != nil {
		fmt.Println("Session creation failed. Error while recording session metadata:", err)
		err = os.Remove(sessionPath)
		if err != nil {
			fmt.Printf(
				"Session clean-up failed. Error while removing directory `%s`: %s",
				sessionPath, err,
			)
		}
		fmt.Printf("Please report this to %s\n", BUG_REPORT_URL)
		os.Exit(1)
	}

	return elaborateSessionInfo(sessionName, sessionUUID)
}

func findSession(sessionName string) (sessionInfo *SessionInfo, found bool, err error) {
	children, err := ioutil.ReadDir(threemuxDir)
	if err != nil {
		return nil, false, err
	}

	for _, child := range children {
		uuid := child.Name()
		dirPath := path.Join(threemuxDir, uuid)
		namePath := path.Join(dirPath, "name")
		nameRaw, err := ioutil.ReadFile(namePath)
		if err != nil {
			return nil, false, err
		}
		nameCleaned := strings.TrimSpace(string(nameRaw))

		if nameCleaned == sessionName {
			return elaborateSessionInfo(sessionName, uuid), true, nil
		}
	}

	return nil, false, nil
}

func refuseNesting() {
	fmt.Println("Refusing to run 3mux inside itself.")
	fmt.Println("If you want to do so anyway, `unset THREEMUX`.")
	os.Exit(1)
}

func existingSessionNames() (map[string]bool, error) {
	names := map[string]bool{}
	children, err := ioutil.ReadDir(threemuxDir)
	if err != nil {
		return nil, err
	}
	for _, child := range children {
		namePath := path.Join(threemuxDir, child.Name(), "name")
		nameRaw, err := ioutil.ReadFile(namePath)
		if err != nil {
			continue
		}
		names[strings.TrimSpace(string(nameRaw))] = true
	}
	return names, nil
}

func lowestFreeSessionName() (string, error) {
	names, err := existingSessionNames()
	if err != nil {
		return "", err
	}
	for i := 0; ; i++ {
		candidate := strconv.Itoa(i)
		if !names[candidate] {
			return candidate, nil
		}
	}
}

func renameSession(oldName, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return fmt.Errorf("New session name must not be empty.")
	}
	sessionInfo, found, err := findSession(oldName)
	if err != nil {
		return fmt.Errorf("Error while querying sessions: %s", err)
	}
	if !found {
		return fmt.Errorf("Failed to find session with name: %s", oldName)
	}
	if newName == oldName {
		return nil
	}
	if _, exists, err := findSession(newName); err != nil {
		return fmt.Errorf("Error while querying sessions: %s", err)
	} else if exists {
		return fmt.Errorf("Session with this name already exists: %s", newName)
	}

	namePath := path.Join(sessionInfo.path, "name")
	tmpPath := path.Join(sessionInfo.path, "name.tmp")
	if err := ioutil.WriteFile(tmpPath, []byte(newName), 0600); err != nil {
		return fmt.Errorf("Failed to rename session: %s", err)
	}
	if err := os.Rename(tmpPath, namePath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("Failed to rename session: %s", err)
	}
	if conn, err := net.Dial("unix", sessionInfo.renamePath); err == nil {
		_, _ = conn.Write([]byte(newName + "\n"))
		conn.Close()
	}
	return nil
}

// log2(36^16) = 82 bits of entropy should be enough
const randIdentChars = "abcdefghijklmnopqrstuvwxyz0123456789"
const randIdentLen = 16

func randomIdentifier() (string, error) {
	out := make([]byte, randIdentLen)
	for i := 0; i < randIdentLen; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(randIdentChars))))
		if err != nil {
			return "", fmt.Errorf("cannot get random number: %w", err)
		}
		out[i] = randIdentChars[int(n.Int64())]
	}
	return string(out), nil
}
