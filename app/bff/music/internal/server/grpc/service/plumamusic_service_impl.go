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

package service

import (
	"context"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/core"
)

// The methods of the Music section that are not served yet answer
// ERR_ENTERPRISE_IS_BLOCKED (400), as the session answers a method no
// service serves: a 500 would be sent again by the clients.

// PlumaMusicGetHome
// plumaMusic.getHome hash:long = plumaMusic.Home;
func (s *Service) PlumaMusicGetHome(ctx context.Context, request *mtproto.TLPlumaMusicGetHome) (*mtproto.PlumaMusic_Home, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getHome - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetHome(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicSearch
// plumaMusic.search q:string filter:PlumaMusicFilter offset:string limit:int = plumaMusic.Items;
func (s *Service) PlumaMusicSearch(ctx context.Context, request *mtproto.TLPlumaMusicSearch) (*mtproto.PlumaMusic_Items, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.search - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicSearch(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetSuggestions
// plumaMusic.getSuggestions q:string = Vector<string>;
func (s *Service) PlumaMusicGetSuggestions(ctx context.Context, request *mtproto.TLPlumaMusicGetSuggestions) (*mtproto.Vector_String, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getSuggestions - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetSuggestions(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetTracks
// plumaMusic.getTracks id:Vector<long> = Vector<PlumaMusicTrack>;
func (s *Service) PlumaMusicGetTracks(ctx context.Context, request *mtproto.TLPlumaMusicGetTracks) (*mtproto.Vector_PlumaMusicTrack, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getTracks - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetTracks(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetAlbum
// plumaMusic.getAlbum id:long = plumaMusic.AlbumFull;
func (s *Service) PlumaMusicGetAlbum(ctx context.Context, request *mtproto.TLPlumaMusicGetAlbum) (*mtproto.PlumaMusic_AlbumFull, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getAlbum - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetAlbum(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetArtist
// plumaMusic.getArtist id:long = plumaMusic.ArtistFull;
func (s *Service) PlumaMusicGetArtist(ctx context.Context, request *mtproto.TLPlumaMusicGetArtist) (*mtproto.PlumaMusic_ArtistFull, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getArtist - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetArtist(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetChart
// plumaMusic.getChart chart:PlumaMusicChart offset:string limit:int hash:long = plumaMusic.Items;
func (s *Service) PlumaMusicGetChart(ctx context.Context, request *mtproto.TLPlumaMusicGetChart) (*mtproto.PlumaMusic_Items, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getChart - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetChart(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetRadio
// plumaMusic.getRadio track_id:long limit:int = plumaMusic.Items;
func (s *Service) PlumaMusicGetRadio(ctx context.Context, request *mtproto.TLPlumaMusicGetRadio) (*mtproto.PlumaMusic_Items, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getRadio - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetRadio(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetLyrics
// plumaMusic.getLyrics track_id:long = plumaMusic.Lyrics;
func (s *Service) PlumaMusicGetLyrics(ctx context.Context, request *mtproto.TLPlumaMusicGetLyrics) (*mtproto.PlumaMusic_Lyrics, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getLyrics - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetLyrics(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetLibrary
// plumaMusic.getLibrary filter:PlumaMusicFilter offset:string limit:int hash:long = plumaMusic.Items;
func (s *Service) PlumaMusicGetLibrary(ctx context.Context, request *mtproto.TLPlumaMusicGetLibrary) (*mtproto.PlumaMusic_Items, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getLibrary - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetLibrary(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetLibraryIds
// plumaMusic.getLibraryIds hash:long = plumaMusic.LibraryIds;
func (s *Service) PlumaMusicGetLibraryIds(ctx context.Context, request *mtproto.TLPlumaMusicGetLibraryIds) (*mtproto.PlumaMusic_LibraryIds, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getLibraryIds - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetLibraryIds(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicSaveToLibrary
// plumaMusic.saveToLibrary flags:# unsave:flags.0?true item:InputPlumaMusicItem = Bool;
func (s *Service) PlumaMusicSaveToLibrary(ctx context.Context, request *mtproto.TLPlumaMusicSaveToLibrary) (*mtproto.Bool, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.saveToLibrary - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicSaveToLibrary(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicCreatePlaylist
// plumaMusic.createPlaylist flags:# title:string about:flags.0?string tracks:Vector<long> = PlumaMusicPlaylist;
func (s *Service) PlumaMusicCreatePlaylist(ctx context.Context, request *mtproto.TLPlumaMusicCreatePlaylist) (*mtproto.PlumaMusicPlaylist, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.createPlaylist - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicCreatePlaylist(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicEditPlaylist
// plumaMusic.editPlaylist flags:# playlist:InputPlumaMusicPlaylist title:flags.0?string about:flags.1?string add:flags.2?Vector<long> remove:flags.3?Vector<long> order:flags.4?Vector<long> = PlumaMusicPlaylist;
func (s *Service) PlumaMusicEditPlaylist(ctx context.Context, request *mtproto.TLPlumaMusicEditPlaylist) (*mtproto.PlumaMusicPlaylist, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.editPlaylist - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicEditPlaylist(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicDeletePlaylist
// plumaMusic.deletePlaylist playlist:InputPlumaMusicPlaylist = Bool;
func (s *Service) PlumaMusicDeletePlaylist(ctx context.Context, request *mtproto.TLPlumaMusicDeletePlaylist) (*mtproto.Bool, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.deletePlaylist - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicDeletePlaylist(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetPlaylist
// plumaMusic.getPlaylist playlist:InputPlumaMusicPlaylist offset:int limit:int hash:long = plumaMusic.PlaylistFull;
func (s *Service) PlumaMusicGetPlaylist(ctx context.Context, request *mtproto.TLPlumaMusicGetPlaylist) (*mtproto.PlumaMusic_PlaylistFull, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getPlaylist - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetPlaylist(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetHistory
// plumaMusic.getHistory offset:string limit:int = plumaMusic.Items;
func (s *Service) PlumaMusicGetHistory(ctx context.Context, request *mtproto.TLPlumaMusicGetHistory) (*mtproto.PlumaMusic_Items, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getHistory - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetHistory(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicClearHistory
// plumaMusic.clearHistory = Bool;
func (s *Service) PlumaMusicClearHistory(ctx context.Context, request *mtproto.TLPlumaMusicClearHistory) (*mtproto.Bool, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.clearHistory - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicClearHistory(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetTrackFile
// plumaMusic.getTrackFile id:long quality:PlumaMusicQuality = plumaMusic.TrackFile;
func (s *Service) PlumaMusicGetTrackFile(ctx context.Context, request *mtproto.TLPlumaMusicGetTrackFile) (*mtproto.PlumaMusic_TrackFile, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getTrackFile - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetTrackFile(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetTrackClip
// plumaMusic.getTrackClip id:long = Document;
func (s *Service) PlumaMusicGetTrackClip(ctx context.Context, request *mtproto.TLPlumaMusicGetTrackClip) (*mtproto.Document, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getTrackClip - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetTrackClip(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicReportPlayback
// plumaMusic.reportPlayback id:long position:int state:PlumaMusicPlaybackState = Bool;
func (s *Service) PlumaMusicReportPlayback(ctx context.Context, request *mtproto.TLPlumaMusicReportPlayback) (*mtproto.Bool, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.reportPlayback - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicReportPlayback(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetListening
// plumaMusic.getListening id:Vector<InputUser> = Vector<PlumaUserListening>;
func (s *Service) PlumaMusicGetListening(ctx context.Context, request *mtproto.TLPlumaMusicGetListening) (*mtproto.Vector_PlumaUserListening, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getListening - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetListening(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetHints
// plumaMusic.getHints q:string = plumaMusic.Items;
func (s *Service) PlumaMusicGetHints(ctx context.Context, request *mtproto.TLPlumaMusicGetHints) (*mtproto.PlumaMusic_Items, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getHints - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetHints(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetPlayer
// plumaMusic.getPlayer = plumaMusic.Player;
func (s *Service) PlumaMusicGetPlayer(ctx context.Context, request *mtproto.TLPlumaMusicGetPlayer) (*mtproto.PlumaMusic_Player, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getPlayer - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetPlayer(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicSavePlayer
// plumaMusic.savePlayer queue:Vector<long> index:int position:int = Bool;
func (s *Service) PlumaMusicSavePlayer(ctx context.Context, request *mtproto.TLPlumaMusicSavePlayer) (*mtproto.Bool, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.savePlayer - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicSavePlayer(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicSetPlaylistCover
// plumaMusic.setPlaylistCover flags:# playlist:InputPlumaMusicPlaylist file:flags.0?InputFile = PlumaMusicPlaylist;
func (s *Service) PlumaMusicSetPlaylistCover(ctx context.Context, request *mtproto.TLPlumaMusicSetPlaylistCover) (*mtproto.PlumaMusicPlaylist, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.setPlaylistCover - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicSetPlaylistCover(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicStartTransfer
// plumaMusic.startTransfer flags:# link:flags.0?string file:flags.1?InputFile = Vector<PlumaMusicTransfer>;
func (s *Service) PlumaMusicStartTransfer(ctx context.Context, request *mtproto.TLPlumaMusicStartTransfer) (*mtproto.Vector_PlumaMusicTransfer, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.startTransfer - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicStartTransfer(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetTransfers
// plumaMusic.getTransfers = Vector<PlumaMusicTransfer>;
func (s *Service) PlumaMusicGetTransfers(ctx context.Context, request *mtproto.TLPlumaMusicGetTransfers) (*mtproto.Vector_PlumaMusicTransfer, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getTransfers - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetTransfers(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetTransferMissing
// plumaMusic.getTransferMissing id:long = Vector<string>;
func (s *Service) PlumaMusicGetTransferMissing(ctx context.Context, request *mtproto.TLPlumaMusicGetTransferMissing) (*mtproto.Vector_String, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getTransferMissing - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetTransferMissing(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicDeleteTransfer
// plumaMusic.deleteTransfer id:long = Bool;
func (s *Service) PlumaMusicDeleteTransfer(ctx context.Context, request *mtproto.TLPlumaMusicDeleteTransfer) (*mtproto.Bool, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.deleteTransfer - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicDeleteTransfer(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetSignInServices
// plumaMusic.getSignInServices = Vector<string>;
func (s *Service) PlumaMusicGetSignInServices(ctx context.Context, request *mtproto.TLPlumaMusicGetSignInServices) (*mtproto.Vector_String, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getSignInServices - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetSignInServices(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicStartSignIn
// plumaMusic.startSignIn service:string = PlumaMusicSignIn;
func (s *Service) PlumaMusicStartSignIn(ctx context.Context, request *mtproto.TLPlumaMusicStartSignIn) (*mtproto.PlumaMusicSignIn, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.startSignIn - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicStartSignIn(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicFinishSignIn
// plumaMusic.finishSignIn id:string ticket:string = PlumaMusicSignIn;
func (s *Service) PlumaMusicFinishSignIn(ctx context.Context, request *mtproto.TLPlumaMusicFinishSignIn) (*mtproto.PlumaMusicSignIn, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.finishSignIn - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicFinishSignIn(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// PlumaMusicGetSignIn
// plumaMusic.getSignIn id:string = PlumaMusicSignIn;
func (s *Service) PlumaMusicGetSignIn(ctx context.Context, request *mtproto.TLPlumaMusicGetSignIn) (*mtproto.PlumaMusicSignIn, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("plumaMusic.getSignIn - metadata: {%s}", c.MD)

	r, err := c.PlumaMusicGetSignIn(request)
	if err != nil {
		return nil, err
	}

	return r, nil
}
