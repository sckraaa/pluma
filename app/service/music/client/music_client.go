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
	PlumaMusicSearch(ctx context.Context, in *mtproto.TLPlumaMusicSearch) (*mtproto.PlumaMusic_Items, error)
	PlumaMusicGetSuggestions(ctx context.Context, in *mtproto.TLPlumaMusicGetSuggestions) (*mtproto.Vector_String, error)
	PlumaMusicGetTracks(ctx context.Context, in *mtproto.TLPlumaMusicGetTracks) (*mtproto.Vector_PlumaMusicTrack, error)
	PlumaMusicGetAlbum(ctx context.Context, in *mtproto.TLPlumaMusicGetAlbum) (*mtproto.PlumaMusic_AlbumFull, error)
	PlumaMusicGetArtist(ctx context.Context, in *mtproto.TLPlumaMusicGetArtist) (*mtproto.PlumaMusic_ArtistFull, error)
	PlumaMusicGetTrackFile(ctx context.Context, in *mtproto.TLPlumaMusicGetTrackFile) (*mtproto.PlumaMusic_TrackFile, error)
	PlumaMusicGetTrackClip(ctx context.Context, in *mtproto.TLPlumaMusicGetTrackClip) (*mtproto.Document, error)
	PlumaMusicGetLibrary(ctx context.Context, in *mtproto.TLPlumaMusicGetLibrary) (*mtproto.PlumaMusic_Items, error)
	PlumaMusicGetLibraryIds(ctx context.Context, in *mtproto.TLPlumaMusicGetLibraryIds) (*mtproto.PlumaMusic_LibraryIds, error)
	PlumaMusicSaveToLibrary(ctx context.Context, in *mtproto.TLPlumaMusicSaveToLibrary) (*mtproto.Bool, error)
	PlumaMusicCreatePlaylist(ctx context.Context, in *mtproto.TLPlumaMusicCreatePlaylist) (*mtproto.PlumaMusicPlaylist, error)
	PlumaMusicEditPlaylist(ctx context.Context, in *mtproto.TLPlumaMusicEditPlaylist) (*mtproto.PlumaMusicPlaylist, error)
	PlumaMusicDeletePlaylist(ctx context.Context, in *mtproto.TLPlumaMusicDeletePlaylist) (*mtproto.Bool, error)
	PlumaMusicGetPlaylist(ctx context.Context, in *mtproto.TLPlumaMusicGetPlaylist) (*mtproto.PlumaMusic_PlaylistFull, error)
	PlumaMusicGetHistory(ctx context.Context, in *mtproto.TLPlumaMusicGetHistory) (*mtproto.PlumaMusic_Items, error)
	PlumaMusicClearHistory(ctx context.Context, in *mtproto.TLPlumaMusicClearHistory) (*mtproto.Bool, error)
	PlumaMusicGetHome(ctx context.Context, in *mtproto.TLPlumaMusicGetHome) (*mtproto.PlumaMusic_Home, error)
	PlumaMusicGetChart(ctx context.Context, in *mtproto.TLPlumaMusicGetChart) (*mtproto.PlumaMusic_Items, error)
	PlumaMusicGetRadio(ctx context.Context, in *mtproto.TLPlumaMusicGetRadio) (*mtproto.PlumaMusic_Items, error)
	PlumaMusicGetLyrics(ctx context.Context, in *mtproto.TLPlumaMusicGetLyrics) (*mtproto.PlumaMusic_Lyrics, error)
	PlumaMusicGetHints(ctx context.Context, in *mtproto.TLPlumaMusicGetHints) (*mtproto.PlumaMusic_Items, error)
	PlumaMusicGetPlayer(ctx context.Context, in *mtproto.TLPlumaMusicGetPlayer) (*mtproto.PlumaMusic_Player, error)
	PlumaMusicSavePlayer(ctx context.Context, in *mtproto.TLPlumaMusicSavePlayer) (*mtproto.Bool, error)
	PlumaMusicSetPlaylistCover(ctx context.Context, in *mtproto.TLPlumaMusicSetPlaylistCover) (*mtproto.PlumaMusicPlaylist, error)
	PlumaMusicStartTransfer(ctx context.Context, in *mtproto.TLPlumaMusicStartTransfer) (*mtproto.Vector_PlumaMusicTransfer, error)
	PlumaMusicGetTransfers(ctx context.Context, in *mtproto.TLPlumaMusicGetTransfers) (*mtproto.Vector_PlumaMusicTransfer, error)
	PlumaMusicGetTransferMissing(ctx context.Context, in *mtproto.TLPlumaMusicGetTransferMissing) (*mtproto.Vector_String, error)
	PlumaMusicDeleteTransfer(ctx context.Context, in *mtproto.TLPlumaMusicDeleteTransfer) (*mtproto.Bool, error)
	PlumaMusicGetSignInServices(ctx context.Context, in *mtproto.TLPlumaMusicGetSignInServices) (*mtproto.Vector_String, error)
	PlumaMusicStartSignIn(ctx context.Context, in *mtproto.TLPlumaMusicStartSignIn) (*mtproto.PlumaMusicSignIn, error)
	PlumaMusicFinishSignIn(ctx context.Context, in *mtproto.TLPlumaMusicFinishSignIn) (*mtproto.PlumaMusicSignIn, error)
	PlumaMusicGetSignIn(ctx context.Context, in *mtproto.TLPlumaMusicGetSignIn) (*mtproto.PlumaMusicSignIn, error)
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
		if out, err := metadata.RpcMetadataToOutgoing(ctx, md); err == nil {
			return out
		}
		// Without the caller the service refuses what is somebody's.
	}
	return ctx
}

// PlumaMusicSearch
// plumaMusic.search q:string filter:PlumaMusicFilter offset:string limit:int = plumaMusic.Items;
func (m *defaultMusicClient) PlumaMusicSearch(ctx context.Context, in *mtproto.TLPlumaMusicSearch) (*mtproto.PlumaMusic_Items, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicSearch(outgoing(ctx), in)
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

// PlumaMusicGetTrackClip is plumaMusic.getTrackClip id:long = Document;
//
// The document comes without a file_reference, as that of
// PlumaMusicGetTrackFile.
func (m *defaultMusicClient) PlumaMusicGetTrackClip(ctx context.Context, in *mtproto.TLPlumaMusicGetTrackClip) (*mtproto.Document, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetTrackClip(outgoing(ctx), in)
}

// PlumaMusicGetLibrary is plumaMusic.getLibrary filter:PlumaMusicFilter offset:string limit:int hash:long = plumaMusic.Items;
func (m *defaultMusicClient) PlumaMusicGetLibrary(ctx context.Context, in *mtproto.TLPlumaMusicGetLibrary) (*mtproto.PlumaMusic_Items, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetLibrary(outgoing(ctx), in)
}

// PlumaMusicGetLibraryIds is plumaMusic.getLibraryIds hash:long = plumaMusic.LibraryIds;
func (m *defaultMusicClient) PlumaMusicGetLibraryIds(ctx context.Context, in *mtproto.TLPlumaMusicGetLibraryIds) (*mtproto.PlumaMusic_LibraryIds, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetLibraryIds(outgoing(ctx), in)
}

// PlumaMusicSaveToLibrary is plumaMusic.saveToLibrary flags:# unsave:flags.0?true item:InputPlumaMusicItem = Bool;
func (m *defaultMusicClient) PlumaMusicSaveToLibrary(ctx context.Context, in *mtproto.TLPlumaMusicSaveToLibrary) (*mtproto.Bool, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicSaveToLibrary(outgoing(ctx), in)
}

// PlumaMusicCreatePlaylist is plumaMusic.createPlaylist flags:# title:string about:flags.0?string tracks:Vector<long> = PlumaMusicPlaylist;
func (m *defaultMusicClient) PlumaMusicCreatePlaylist(ctx context.Context, in *mtproto.TLPlumaMusicCreatePlaylist) (*mtproto.PlumaMusicPlaylist, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicCreatePlaylist(outgoing(ctx), in)
}

// PlumaMusicEditPlaylist is plumaMusic.editPlaylist flags:# playlist:InputPlumaMusicPlaylist title:flags.0?string about:flags.1?string add:flags.2?Vector<long> remove:flags.3?Vector<long> order:flags.4?Vector<long> = PlumaMusicPlaylist;
func (m *defaultMusicClient) PlumaMusicEditPlaylist(ctx context.Context, in *mtproto.TLPlumaMusicEditPlaylist) (*mtproto.PlumaMusicPlaylist, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicEditPlaylist(outgoing(ctx), in)
}

// PlumaMusicDeletePlaylist is plumaMusic.deletePlaylist playlist:InputPlumaMusicPlaylist = Bool;
func (m *defaultMusicClient) PlumaMusicDeletePlaylist(ctx context.Context, in *mtproto.TLPlumaMusicDeletePlaylist) (*mtproto.Bool, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicDeletePlaylist(outgoing(ctx), in)
}

// PlumaMusicGetPlaylist is plumaMusic.getPlaylist playlist:InputPlumaMusicPlaylist offset:int limit:int hash:long = plumaMusic.PlaylistFull;
func (m *defaultMusicClient) PlumaMusicGetPlaylist(ctx context.Context, in *mtproto.TLPlumaMusicGetPlaylist) (*mtproto.PlumaMusic_PlaylistFull, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetPlaylist(outgoing(ctx), in)
}

// PlumaMusicGetHistory is plumaMusic.getHistory offset:string limit:int = plumaMusic.Items;
func (m *defaultMusicClient) PlumaMusicGetHistory(ctx context.Context, in *mtproto.TLPlumaMusicGetHistory) (*mtproto.PlumaMusic_Items, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetHistory(outgoing(ctx), in)
}

// PlumaMusicClearHistory is plumaMusic.clearHistory = Bool;
func (m *defaultMusicClient) PlumaMusicClearHistory(ctx context.Context, in *mtproto.TLPlumaMusicClearHistory) (*mtproto.Bool, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicClearHistory(outgoing(ctx), in)
}

// PlumaMusicGetHome is plumaMusic.getHome hash:long = plumaMusic.Home;
func (m *defaultMusicClient) PlumaMusicGetHome(ctx context.Context, in *mtproto.TLPlumaMusicGetHome) (*mtproto.PlumaMusic_Home, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetHome(outgoing(ctx), in)
}

// PlumaMusicGetChart is plumaMusic.getChart chart:PlumaMusicChart offset:string limit:int hash:long = plumaMusic.Items;
func (m *defaultMusicClient) PlumaMusicGetChart(ctx context.Context, in *mtproto.TLPlumaMusicGetChart) (*mtproto.PlumaMusic_Items, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetChart(outgoing(ctx), in)
}

// PlumaMusicGetRadio is plumaMusic.getRadio track_id:long limit:int = plumaMusic.Items;
func (m *defaultMusicClient) PlumaMusicGetRadio(ctx context.Context, in *mtproto.TLPlumaMusicGetRadio) (*mtproto.PlumaMusic_Items, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetRadio(outgoing(ctx), in)
}

// PlumaMusicGetLyrics is plumaMusic.getLyrics track_id:long = plumaMusic.Lyrics;
func (m *defaultMusicClient) PlumaMusicGetLyrics(ctx context.Context, in *mtproto.TLPlumaMusicGetLyrics) (*mtproto.PlumaMusic_Lyrics, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetLyrics(outgoing(ctx), in)
}

// PlumaMusicGetHints is plumaMusic.getHints q:string = plumaMusic.Items;
func (m *defaultMusicClient) PlumaMusicGetHints(ctx context.Context, in *mtproto.TLPlumaMusicGetHints) (*mtproto.PlumaMusic_Items, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetHints(outgoing(ctx), in)
}

// PlumaMusicGetPlayer is plumaMusic.getPlayer = plumaMusic.Player;
func (m *defaultMusicClient) PlumaMusicGetPlayer(ctx context.Context, in *mtproto.TLPlumaMusicGetPlayer) (*mtproto.PlumaMusic_Player, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetPlayer(outgoing(ctx), in)
}

// PlumaMusicSavePlayer is plumaMusic.savePlayer queue:Vector<long> index:int position:int = Bool;
func (m *defaultMusicClient) PlumaMusicSavePlayer(ctx context.Context, in *mtproto.TLPlumaMusicSavePlayer) (*mtproto.Bool, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicSavePlayer(outgoing(ctx), in)
}

// PlumaMusicSetPlaylistCover is plumaMusic.setPlaylistCover flags:# playlist:InputPlumaMusicPlaylist file:flags.0?InputFile = PlumaMusicPlaylist;
func (m *defaultMusicClient) PlumaMusicSetPlaylistCover(ctx context.Context, in *mtproto.TLPlumaMusicSetPlaylistCover) (*mtproto.PlumaMusicPlaylist, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicSetPlaylistCover(outgoing(ctx), in)
}

// PlumaMusicStartTransfer is plumaMusic.startTransfer flags:# link:flags.0?string file:flags.1?InputFile = Vector<PlumaMusicTransfer>;
func (m *defaultMusicClient) PlumaMusicStartTransfer(ctx context.Context, in *mtproto.TLPlumaMusicStartTransfer) (*mtproto.Vector_PlumaMusicTransfer, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicStartTransfer(outgoing(ctx), in)
}

// PlumaMusicGetTransfers is plumaMusic.getTransfers = Vector<PlumaMusicTransfer>;
func (m *defaultMusicClient) PlumaMusicGetTransfers(ctx context.Context, in *mtproto.TLPlumaMusicGetTransfers) (*mtproto.Vector_PlumaMusicTransfer, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetTransfers(outgoing(ctx), in)
}

// PlumaMusicGetTransferMissing is plumaMusic.getTransferMissing id:long = Vector<string>;
func (m *defaultMusicClient) PlumaMusicGetTransferMissing(ctx context.Context, in *mtproto.TLPlumaMusicGetTransferMissing) (*mtproto.Vector_String, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetTransferMissing(outgoing(ctx), in)
}

// PlumaMusicDeleteTransfer is plumaMusic.deleteTransfer id:long = Bool;
func (m *defaultMusicClient) PlumaMusicDeleteTransfer(ctx context.Context, in *mtproto.TLPlumaMusicDeleteTransfer) (*mtproto.Bool, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicDeleteTransfer(outgoing(ctx), in)
}

// PlumaMusicGetSignInServices is plumaMusic.getSignInServices = Vector<string>;
func (m *defaultMusicClient) PlumaMusicGetSignInServices(ctx context.Context, in *mtproto.TLPlumaMusicGetSignInServices) (*mtproto.Vector_String, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetSignInServices(outgoing(ctx), in)
}

// PlumaMusicStartSignIn is plumaMusic.startSignIn service:string = PlumaMusicSignIn;
func (m *defaultMusicClient) PlumaMusicStartSignIn(ctx context.Context, in *mtproto.TLPlumaMusicStartSignIn) (*mtproto.PlumaMusicSignIn, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicStartSignIn(outgoing(ctx), in)
}

// PlumaMusicFinishSignIn is plumaMusic.finishSignIn id:string ticket:string = PlumaMusicSignIn;
func (m *defaultMusicClient) PlumaMusicFinishSignIn(ctx context.Context, in *mtproto.TLPlumaMusicFinishSignIn) (*mtproto.PlumaMusicSignIn, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicFinishSignIn(outgoing(ctx), in)
}

// PlumaMusicGetSignIn is plumaMusic.getSignIn id:string = PlumaMusicSignIn;
func (m *defaultMusicClient) PlumaMusicGetSignIn(ctx context.Context, in *mtproto.TLPlumaMusicGetSignIn) (*mtproto.PlumaMusicSignIn, error) {
	return mtproto.NewRPCPlumaMusicClient(m.cli.Conn()).PlumaMusicGetSignIn(outgoing(ctx), in)
}
