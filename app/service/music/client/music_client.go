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

// Package musicclient is the client of the music service for bff.
package musicclient

import (
	"context"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"

	"github.com/zeromicro/go-zero/zrpc"
)

// MusicClient is what bff asks the music service: the methods of
// mtproto.RPCPlumaMusic it serves, with the caller's metadata.
type MusicClient interface {
	PlumaMusicGetSuggestions(ctx context.Context, in *mtproto.TLPlumaMusicGetSuggestions) (*mtproto.Vector_String, error)
	PlumaMusicGetTracks(ctx context.Context, in *mtproto.TLPlumaMusicGetTracks) (*mtproto.Vector_PlumaMusicTrack, error)
	PlumaMusicGetAlbum(ctx context.Context, in *mtproto.TLPlumaMusicGetAlbum) (*mtproto.PlumaMusic_AlbumFull, error)
	PlumaMusicGetArtist(ctx context.Context, in *mtproto.TLPlumaMusicGetArtist) (*mtproto.PlumaMusic_ArtistFull, error)
	PlumaMusicGetTrackFile(ctx context.Context, in *mtproto.TLPlumaMusicGetTrackFile) (*mtproto.PlumaMusic_TrackFile, error)
}

type defaultMusicClient struct {
	cli zrpc.Client
}

// NewMusicClient returns the client of the service behind cli.
func NewMusicClient(cli zrpc.Client) MusicClient {
	return &defaultMusicClient{cli: cli}
}

// outgoing passes the metadata of the caller's request on.
func outgoing(ctx context.Context) context.Context {
	if md := metadata.RpcMetadataFromIncoming(ctx); md != nil {
		ctx, _ = metadata.RpcMetadataToOutgoing(ctx, md)
	}
	return ctx
}

// PlumaMusicGetSuggestions
// plumaMusic.getSuggestions q:string = Vector<string>;
func (m *defaultMusicClient) PlumaMusicGetSuggestions(ctx context.Context, in *mtproto.TLPlumaMusicGetSuggestions) (*mtproto.Vector_String, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetSuggestions(outgoing(ctx), in)
}

// PlumaMusicGetTracks
// plumaMusic.getTracks id:Vector<long> = Vector<PlumaMusicTrack>;
func (m *defaultMusicClient) PlumaMusicGetTracks(ctx context.Context, in *mtproto.TLPlumaMusicGetTracks) (*mtproto.Vector_PlumaMusicTrack, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetTracks(outgoing(ctx), in)
}

// PlumaMusicGetAlbum
// plumaMusic.getAlbum id:long = plumaMusic.AlbumFull;
func (m *defaultMusicClient) PlumaMusicGetAlbum(ctx context.Context, in *mtproto.TLPlumaMusicGetAlbum) (*mtproto.PlumaMusic_AlbumFull, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetAlbum(outgoing(ctx), in)
}

// PlumaMusicGetArtist
// plumaMusic.getArtist id:long = plumaMusic.ArtistFull;
func (m *defaultMusicClient) PlumaMusicGetArtist(ctx context.Context, in *mtproto.TLPlumaMusicGetArtist) (*mtproto.PlumaMusic_ArtistFull, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetArtist(outgoing(ctx), in)
}

// PlumaMusicGetTrackFile
// plumaMusic.getTrackFile id:long quality:PlumaMusicQuality = plumaMusic.TrackFile;
//
// The document comes without a file_reference: bff makes it for the user
// who asked (pkg/musicfiles).
func (m *defaultMusicClient) PlumaMusicGetTrackFile(ctx context.Context, in *mtproto.TLPlumaMusicGetTrackFile) (*mtproto.PlumaMusic_TrackFile, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetTrackFile(outgoing(ctx), in)
}
