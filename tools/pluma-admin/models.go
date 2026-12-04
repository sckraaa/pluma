// Copyright 2026 The Pluma Authors
//  All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/teamgram/marmota/pkg/net/rpcx"
	"github.com/teamgram/marmota/pkg/stores/sqlx"
	"github.com/teamgram/proto/mtproto"
	dfs_client "github.com/teamgram/teamgram-server/app/service/dfs/client"
	media_client "github.com/teamgram/teamgram-server/app/service/media/client"
	"github.com/teamgram/teamgram-server/pkg/catalog/importer"
	"github.com/teamgram/teamgram-server/pkg/clientmodels"
	"github.com/teamgram/teamgram-server/pkg/conf"
	"github.com/teamgram/teamgram-server/pkg/userbox"

	"github.com/zeromicro/go-zero/zrpc"
)

// modelDocuments stores files as documents: importer.RPCDocuments.
type modelDocuments interface {
	Import(ctx context.Context, doc *mtproto.Document, file []byte, thumbs map[string][]byte, id int64) (*mtproto.Document, error)
}

// modelStore keeps the rows: *clientmodels.Store.
type modelStore interface {
	List(ctx context.Context, kind clientmodels.Kind) ([]clientmodels.Model, error)
	Replace(ctx context.Context, models []clientmodels.Model) error
}

// openModels returns the store and the documents of the config; replaced by
// the tests.
var openModels = func(configFile string) (modelStore, modelDocuments, error) {
	var c struct {
		Mysql       sqlx.Config
		DfsClient   zrpc.RpcClientConf
		MediaClient zrpc.RpcClientConf
	}
	if err := conf.Load(configFile, &c); err != nil {
		return nil, nil, fmt.Errorf("config %s: %w", configFile, err)
	}
	db, err := userbox.Open(c.Mysql.DSN)
	if err != nil {
		return nil, nil, err
	}
	return clientmodels.NewStore(db), importer.RPCDocuments{
		Dfs:   dfs_client.NewDfsClient(rpcx.GetCachedRpcClient(c.DfsClient)),
		Media: media_client.NewMediaClient(rpcx.GetCachedRpcClient(c.MediaClient)),
	}, nil
}

// modelsCommand runs models fetch, import and list (task 121,
// docs/ops/client-models.md): the files the clients recognise speech with.
func modelsCommand(args []string, configFile string, stdout io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Hour)
	defer cancel()
	switch {
	case len(args) == 3 && args[1] == "fetch":
		return fetchModels(ctx, clientmodels.Manifest, args[2], stdout)
	case len(args) == 3 && args[1] == "import":
		store, docs, err := openModels(configFile)
		if err != nil {
			return err
		}
		return importModels(ctx, clientmodels.Manifest, args[2], store, docs, stdout)
	case len(args) == 2 && args[1] == "list":
		store, _, err := openModels(configFile)
		if err != nil {
			return err
		}
		for _, kind := range []clientmodels.Kind{clientmodels.Speech, clientmodels.Voip} {
			list, err := store.List(ctx, kind)
			if err != nil {
				return err
			}
			for _, m := range list {
				fmt.Fprintf(stdout, "%s\t%s\tfrom version %d\t%s\t%s\tdocument %d\n", m.Kind, m.Line, m.MinVersion, strings.Join(m.Languages, ","), m.FileName, m.DocumentID)
			}
		}
		return nil
	}
	return errUsage
}

// modelPath is the place of a file in the directory of models: files of one
// name differ by their sum.
func modelPath(dir string, f clientmodels.File) string {
	return filepath.Join(dir, f.SHA256[:16]+"-"+f.Name)
}

// readModel returns the bytes of a downloaded file, whole and unchanged.
func readModel(dir string, f clientmodels.File) ([]byte, error) {
	data, err := os.ReadFile(modelPath(dir, f))
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(data); int64(len(data)) != f.Size || hex.EncodeToString(sum[:]) != f.SHA256 {
		return nil, fmt.Errorf("%s: not the file of the manifest", modelPath(dir, f))
	}
	return data, nil
}

func fetchModels(ctx context.Context, files []clientmodels.File, dir string, stdout io.Writer) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	for _, f := range files {
		if _, err := readModel(dir, f); err == nil {
			continue
		}
		if err := fetchModel(ctx, f, dir); err != nil {
			return fmt.Errorf("%s: %w", f.URL, err)
		}
		fmt.Fprintf(stdout, "%s: %d bytes\n", f.Name, f.Size)
	}
	fmt.Fprintf(stdout, "models: %d files in %s\n", len(files), dir)
	return nil
}

func fetchModel(ctx context.Context, f clientmodels.File, dir string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, f.Size+1))
	if err != nil {
		return err
	}
	if err = os.WriteFile(modelPath(dir, f), data, 0o600); err != nil {
		return err
	}
	_, err = readModel(dir, f)
	return err
}

// importModels stores the files not stored yet and puts the manifest in place
// of the rows. A file keeps its document: the clients tell an update by a new
// id.
func importModels(ctx context.Context, files []clientmodels.File, dir string, store modelStore, docs modelDocuments, stdout io.Writer) error {
	known := map[string]int64{}
	for _, kind := range []clientmodels.Kind{clientmodels.Speech, clientmodels.Voip} {
		list, err := store.List(ctx, kind)
		if err != nil {
			return err
		}
		for _, m := range list {
			known[m.SHA256] = m.DocumentID
		}
	}
	rows := make([]clientmodels.Model, 0, len(files))
	stored := 0
	for i, f := range files {
		id, ok := known[f.SHA256]
		if !ok {
			data, err := readModel(dir, f)
			if err != nil {
				return err
			}
			mime := "application/octet-stream"
			if strings.HasSuffix(f.Name, ".gz") {
				mime = "application/gzip"
			}
			d, err := docs.Import(ctx, mtproto.MakeTLDocument(&mtproto.Document{
				Date:     int32(time.Now().Unix()), //nolint:gosec // G115: a TL date
				MimeType: mime,
				Attributes: []*mtproto.DocumentAttribute{
					mtproto.MakeTLDocumentAttributeFilename(&mtproto.DocumentAttribute{FileName: f.Name}).To_DocumentAttribute(),
				},
			}).To_Document(), data, nil, 0)
			if err != nil {
				return fmt.Errorf("%s: %w", f.Name, err)
			}
			id = d.GetId()
			stored++
			fmt.Fprintf(stdout, "%s: document %d\n", f.Name, id)
		}
		rows = append(rows, clientmodels.Model{
			Kind: f.Kind, Line: f.Line, MinVersion: f.MinVersion, Position: i, FileName: f.Name,
			Languages: f.Languages, SHA256: f.SHA256, DocumentID: id,
		})
	}
	if err := store.Replace(ctx, rows); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "models: %d files (%d stored now)\n", len(rows), stored)
	return nil
}
