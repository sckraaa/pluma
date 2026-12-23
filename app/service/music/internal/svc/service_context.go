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

package svc

import (
	"context"
	"fmt"

	"github.com/teamgram/marmota/pkg/net/rpcx"
	dfs_client "github.com/teamgram/teamgram-server/app/service/dfs/client"
	idgen_client "github.com/teamgram/teamgram-server/app/service/idgen/client"
	media_client "github.com/teamgram/teamgram-server/app/service/media/client"
	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/config"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/home"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/app/service/music/internal/renditions"
	"github.com/teamgram/teamgram-server/app/service/music/internal/search"
	"github.com/teamgram/teamgram-server/app/service/music/internal/signin"
	"github.com/teamgram/teamgram-server/app/service/music/internal/transfer"
	"github.com/teamgram/teamgram-server/app/service/music/internal/watch"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
	"github.com/teamgram/teamgram-server/pkg/musicsignin"
	"github.com/teamgram/teamgram-server/pkg/webfetch"

	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"golang.org/x/sync/singleflight"
	"google.golang.org/protobuf/proto"
)

// ServiceContext is what the handlers share.
type ServiceContext struct {
	Config   config.Config
	Engine   *engine.Client
	Registry *registry.Registry
	// Search answers the searches of the catalog (task 136).
	Search *search.Searcher
	// Files is the cache of the audio files (task 135).
	Files *renditions.Files
	// Clips is the cache of their music videos (task 155), nil without the
	// service that takes them.
	Clips *renditions.Clips
	// Watch tells the operator whether the engine, the videos and the
	// source work (task 133).
	Watch *watch.Watch
	// Library is what each user saved, their playlists and history.
	Library *musiclibrary.Store
	// Lists reads the lists of other music services, nil without the service
	// of the videos; Transfers moves them here (task 157).
	Lists     Lists
	Transfers *transfer.Mover
	// SignIns reads the libraries of those who signed in to another
	// service (task 166), nil without the service of the videos.
	SignIns *signin.Reader
	// Dfs reads the files with lists people upload.
	Dfs dfs_client.DfsClient
	// Home makes the charts, the home screen and the radio (task 138).
	Home *home.Home
	// Photos stores the covers drawn of playlists, Media the pictures their
	// owners upload.
	Photos registry.Photos
	Media  media_client.MediaClient
	// Drawing are the covers drawn now, by playlist.
	Drawing singleflight.Group
}

// Lists reads the list a link leads to (*clips.Client).
type Lists interface {
	List(ctx context.Context, link string) (*clips.List, error)
}

// NewServiceContext connects the service. A configuration that cannot work
// stops it at its start; an engine that does not answer does not: the
// service answers from the registry and MUSIC_UNAVAILABLE for the rest.
func NewServiceContext(c config.Config) (*ServiceContext, error) {
	e, err := engine.New(c.Engine)
	if err != nil {
		return nil, err
	}
	db, err := sqlx.NewMysql(c.Mysql.DSN).RawDB()
	if err != nil {
		return nil, fmt.Errorf("music: mysql: %w", err)
	}
	if c.Mysql.Active > 0 {
		db.SetMaxOpenConns(c.Mysql.Active)
		db.SetMaxIdleConns(c.Mysql.Active)
	}
	mediaClient := media_client.NewMediaClient(rpcx.GetCachedRpcClient(c.Media))
	dfsClient := dfs_client.NewDfsClient(rpcx.GetCachedRpcClient(c.Dfs))
	photos := Photos{RPCPhotos: webfetch.RPCPhotos{
		Dfs:   dfsClient,
		Media: mediaClient,
	}}
	reg := registry.New(db, e, photos)
	ids := idgen_client.NewIDGenClient2(rpcx.GetCachedRpcClient(c.IdGen))
	files, err := renditions.New(c.Renditions, db, e, reg, &ids)
	if err != nil {
		return nil, err
	}
	backends := map[string]watch.Backend{"engine": e}
	store := kv.NewStore(c.KV)
	find := search.New(e, reg, store, c.SearchWait)
	library := musiclibrary.New(db)
	var videos *renditions.Clips
	var outer Lists
	var mover *transfer.Mover
	var signIns *signin.Reader
	if c.Clips.On() {
		source, err := clips.NewClient(c.Clips.URL)
		if err != nil {
			return nil, err
		}
		backends["clips"] = source
		reg.UseCatalogs(source)
		files.UseUploads(source)
		find.UseOutside(source)
		outer = source
		mover = transfer.New(library, find, source, reg, transfer.Gap)
		signIns = signin.New(musicsignin.Services(c.SignIn.GoogleClientID, c.SignIn.SpotifyClientID), musicsignin.NewStore(store), source, library, mover.Wake)
		if videos, err = renditions.NewClips(c.Clips, c.Renditions, db, e, source, photos, &ids); err != nil {
			return nil, err
		}
	}
	lists, err := home.New(c.Charts, reg, library, e)
	if err != nil {
		return nil, err
	}
	return &ServiceContext{
		Config:    c,
		Engine:    e,
		Registry:  reg,
		Search:    find,
		Files:     files,
		Clips:     videos,
		Watch:     watch.New(c.Canary, e, backends),
		Library:   library,
		Home:      lists,
		Lists:     outer,
		Transfers: mover,
		SignIns:   signIns,
		Dfs:       dfsClient,
		Photos:    photos,
		Media:     mediaClient,
	}, nil
}

// Photos stores covers as photos of no user, as the previews of links are
// (pkg/webfetch), and keeps each as the protobuf of its mtproto.Photo.
type Photos struct {
	webfetch.RPCPhotos
}

// UploadPhoto stores jpeg and returns the protobuf of its photo.
func (p Photos) UploadPhoto(ctx context.Context, jpeg []byte) ([]byte, error) {
	photo, err := p.RPCPhotos.UploadPhoto(ctx, jpeg)
	if err != nil {
		return nil, err
	}
	b, err := proto.Marshal(photo)
	if err != nil {
		return nil, fmt.Errorf("music: a photo of a cover: %w", err)
	}
	return b, nil
}
