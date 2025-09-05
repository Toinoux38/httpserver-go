
package main

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/fsnotify/fsnotify"
)

type FileServer struct {
	sync.RWMutex
	files map[string][]byte
	watchDir string
}

// steal from https://github.com/gorilla/mux
func NewFileServer(dir string) (*FileServer, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create directory: %v", err)
	}

	fs := &FileServer{
		files:    make(map[string][]byte),
		watchDir: dir,
	}

	// initial load of files
	if err := fs.loadFiles(); err != nil {
		return nil, fmt.Errorf("failed to load files: %v", err)
	}

	// start watching for file changes
	if err := fs.watch(); err != nil {
		return nil, fmt.Errorf("failed to start file watcher: %v", err)
	}

	return fs, nil
}

func (fs *FileServer) loadFiles() error {
	fs.Lock()
	defer fs.Unlock()

	entries, err := os.ReadDir(fs.watchDir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			content, err := ioutil.ReadFile(filepath.Join(fs.watchDir, entry.Name()))
			if err != nil {
				return fmt.Errorf("error reading file %s: %v", entry.Name(), err)
			}
			fs.files[entry.Name()] = content
		}
	}
	return nil
}

func (fs *FileServer) watch() error {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}

	go func() {
		defer watcher.Close()

		for {
			select {
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}

				filename := filepath.Base(event.Name)

				// chatgpt i was tired. sorry.
				fs.Lock()
				switch {
				case event.Op&fsnotify.Create == fsnotify.Create || event.Op&fsnotify.Write == fsnotify.Write:
					content, err := ioutil.ReadFile(event.Name)
					if err == nil {
						fs.files[filename] = content
						log.Printf("File updated: %s", filename)
					}
				case event.Op&fsnotify.Remove == fsnotify.Remove || event.Op&fsnotify.Rename == fsnotify.Rename:
					delete(fs.files, filename)
					log.Printf("File removed: %s", filename)
				}
				fs.Unlock()

			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				log.Printf("Error watching files: %v", err)
			}
		}
	}()

	err = watcher.Add(fs.watchDir)
	if err != nil {
		return fmt.Errorf("error adding watcher: %v", err)
	}

	return nil
}

func (fs *FileServer) listFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	fs.RLock()
	defer fs.RUnlock()

	files := make([]string, 0, len(fs.files))
	for filename := range fs.files {
		files = append(files, filename)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(files)
}

func (fs *FileServer) getFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	filename := r.URL.Path[len("/get/"):]
	if filename == "" {
		http.Error(w, "Filename is required", http.StatusBadRequest)
		return
	}

	fs.RLock()
	content, exists := fs.files[filename]
	fs.RUnlock()

	if !exists {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(content)
}

func main() {
	// create a directory to watch
	watchDir := "./files"
	
	fs, err := NewFileServer(watchDir)
	if err != nil {
		log.Fatalf("Failed to create file server: %v", err)
	}

	// setup HTTP server
	mux := http.NewServeMux()
	mux.HandleFunc("/_files", fs.listFiles)
	mux.HandleFunc("/get/", fs.getFile)

	// use port 0 to get an available port (yeah i just discovered that)
	server := &http.Server{
		Addr:    ":0",
		Handler: mux,
	}

	// get actual port being used
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	log.Printf("Starting server on http://localhost:%d", port)
	log.Printf("Watching directory: %s", watchDir)
	server.Addr = fmt.Sprintf(":%d", port)
	log.Fatal(server.ListenAndServe())
}
