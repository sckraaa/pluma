// Copyright 2022 Teamgram Authors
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
//
// Author: teamgramio (teamgram.io@gmail.com)
//

package dao

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/teamgram/marmota/pkg/hack"
	"github.com/teamgram/marmota/pkg/stores/sqlc"
	"github.com/teamgram/marmota/pkg/stores/sqlx"
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/media/internal/dal/dataobject"

	"github.com/zeromicro/go-zero/core/jsonx"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
)

var (
	cacheDocumentPrefix   = "document"
	GenCacheDocumentKey   = genCacheDocumentKey
	ParseCacheDocumentKey = parseCacheDocumentKey
)

func genCacheDocumentKey(id int64) string {
	return fmt.Sprintf("%s_%d", cacheDocumentPrefix, id)
}

func parseCacheDocumentKey(k string) int64 {
	if strings.HasPrefix(k, cacheDocumentPrefix+"_") {
		v, _ := strconv.ParseInt(k[len(cacheDocumentPrefix)+1:], 10, 64)
		return v
	}

	return 0
}

// MakeDocumentByDO
/*
document#1e87342b flags:#
	id:long
	access_hash:long
	file_reference:bytes
	date:int
	mime_type:string
	size:int
	thumbs:flags.0?Vector<PhotoSize>
	video_thumbs:flags.1?Vector<VideoSize>
	dc_id:int
	attributes:Vector<DocumentAttribute> = Document;
*/
func (m *Dao) MakeDocumentByDO(
	ctx context.Context,
	document *mtproto.Document,
	id int64,
	do *dataobject.DocumentsDO,
	thumbs []*mtproto.PhotoSize,
	videoThumbs []*mtproto.VideoSize) {
	if do == nil {
		document.Id = id
		mtproto.MakeTLDocumentEmpty(document)
		return
	}

	mtproto.MakeTLDocument(document)
	document.Id = do.DocumentId
	document.AccessHash = do.AccessHash
	document.FileReference = []byte{}
	document.Date = int32(do.Date2)
	if document.Date == 0 {
		document.Date = int32(time.Now().Unix())
	}
	document.MimeType = do.MimeType
	document.Size2_INT32 = int32(do.FileSize)
	document.Size2_INT64 = do.FileSize

	if do.ThumbId != 0 && do.VideoThumbId != 0 {
		if len(thumbs) > 0 && len(videoThumbs) > 0 {
			document.Thumbs = thumbs
			document.VideoThumbs = videoThumbs
		} else {
			mr.FinishVoid(
				func() {
					document.Thumbs = m.GetPhotoSizeListV2(ctx, do.ThumbId)
				},
				func() {
					document.VideoThumbs = m.GetVideoSizeList(ctx, do.VideoThumbId)
				})
		}
	} else {
		// thumbs
		if do.ThumbId != 0 {
			if len(thumbs) > 0 {
				document.Thumbs = thumbs
			} else {
				document.Thumbs = m.GetPhotoSizeListV2(ctx, do.ThumbId)
			}
		}

		// video_thumbs
		if do.VideoThumbId != 0 {
			if len(videoThumbs) > 0 {
				document.VideoThumbs = videoThumbs
			} else {
				document.VideoThumbs = m.GetVideoSizeList(ctx, do.VideoThumbId)
			}
		}
	}

	document.DcId = 1
	err := jsonx.UnmarshalFromString(do.Attributes, &document.Attributes)
	if err != nil {
		logx.WithContext(ctx).Errorf("makeDocumentByDO - error: %v", err)
	}
	if document.Attributes == nil {
		document.Attributes = []*mtproto.DocumentAttribute{}
	}
	document = document.FixData()
}

// GetDocumentById returns the document of id, documentEmpty for an id there is
// none by. A read that failed is an error, not a missing document: what a
// client is told of the two is not the same.
func (m *Dao) GetDocumentById(ctx context.Context, id int64) (*mtproto.Document, error) {
	var (
		key      = genCacheDocumentKey(id)
		document = new(mtproto.Document)
	)

	err := m.CachedConn.QueryRow(ctx, document, key, func(ctx context.Context, conn *sqlx.DB, v interface{}) error {
		do, err := m.DocumentsDAO.SelectByDocumentId(ctx, id)
		if err != nil {
			logx.WithContext(ctx).Errorf("GetDocumentById(%d) - error: %v", id, err)
			return err
		}
		if do == nil {
			logx.WithContext(ctx).Infof("not found document by id: %d", id)
			return sqlc.ErrNotFound
		}

		m.MakeDocumentByDO(ctx, v.(*mtproto.Document), id, do, nil, nil)
		return nil
	})
	switch {
	case errors.Is(err, sqlc.ErrNotFound):
		document = mtproto.MakeTLDocumentEmpty(&mtproto.Document{
			Id: id,
		}).To_Document()
	case err != nil:
		return nil, err
	default:
		document = document.FixData()
	}

	return document, nil
}

func (m *Dao) GetDocumentListByIdList(ctx context.Context, idList []int64) []*mtproto.Document {
	rList, err := mr.MapReduce(
		func(source chan<- int64) {
			for _, id2 := range idList {
				source <- id2
			}
		},
		func(id2 int64, writer mr.Writer[*mtproto.Document], cancel func(error)) {
			document := new(mtproto.Document)
			// since2 := timex.Now()
			err := m.GetCache(ctx, genCacheDocumentKey(id2), document)
			if err != nil {
				if err != sqlc.ErrNotFound {
					cancel(err)
				} else {
					//
				}
			} else if document != nil {
				writer.Write(document.FixData())
			}
			// logx.WithDuration(timex.Since(since2)).Infof("getCache: %v", do)
		},
		func(pipe <-chan *mtproto.Document, writer mr.Writer[[]*mtproto.Document], cancel func(error)) {
			var documentList2 []*mtproto.Document
			for p := range pipe {
				documentList2 = append(documentList2, p)
			}
			writer.Write(documentList2)
		})
	if err != nil {
		logx.WithContext(ctx).Errorf("findListByIdList - %v", err)
	}

	var documentList []*mtproto.Document
	if rList != nil {
		documentList = rList
	}
	// logx.Infof("doList: %v", doList)

	if len(documentList) == len(idList) {
		return documentList
	}

	var (
		idList2 []int64
	)

	for _, id2 := range idList {
		for i := 0; i < len(documentList); i++ {
			if documentList[i].Id == id2 {
				goto Line100
			}
		}
		idList2 = append(idList2, id2)
	Line100:
	}

	var (
		thumbSizeIdList      = make([]int64, 0)
		videoThumbSizeIdList = make([]int64, 0)
	)
	missDoList, _ := m.DocumentsDAO.SelectByDocumentIdListWithCB(
		ctx,
		idList2,
		func(sz, i int, v *dataobject.DocumentsDO) {
			if v.ThumbId != 0 {
				thumbSizeIdList = append(thumbSizeIdList, v.ThumbId)
			}
			if v.VideoThumbId != 0 {
				videoThumbSizeIdList = append(videoThumbSizeIdList, v.VideoThumbId)
			}
			v.Id = int64(i)
		})

	if len(missDoList) == 0 {
		return documentList
	}

	var (
		thumbSizeListList      map[int64][]*mtproto.PhotoSize
		videoThumbSizeListList map[int64][]*mtproto.VideoSize
		missDocumentList       = make([]*mtproto.Document, len(missDoList))
	)
	if len(thumbSizeIdList) > 0 && len(videoThumbSizeIdList) > 0 {
		mr.FinishVoid(
			func() {
				thumbSizeListList = m.GetPhotoSizeListList(ctx, thumbSizeIdList)
			},
			func() {
				videoThumbSizeListList = m.GetVideoSizeListList(ctx, videoThumbSizeIdList)
			})
	} else {
		if len(thumbSizeIdList) != 0 {
			thumbSizeListList = m.GetPhotoSizeListList(ctx, thumbSizeIdList)
		}
		if len(videoThumbSizeIdList) != 0 {
			videoThumbSizeListList = m.GetVideoSizeListList(ctx, videoThumbSizeIdList)
		}
	}

	mr.ForEach(
		func(source chan<- interface{}) {
			for i := 0; i < len(missDoList); i++ {
				source <- &missDoList[i]
			}
		},
		func(item interface{}) {
			var (
				do       = item.(*dataobject.DocumentsDO)
				document = new(mtproto.Document)
			)
			m.MakeDocumentByDO(ctx, document, do.DocumentId, do, thumbSizeListList[do.ThumbId], videoThumbSizeListList[do.VideoThumbId])
			m.SetCache(ctx, genCacheDocumentKey(do.DocumentId), document)
			missDocumentList[do.Id] = document
		})

	return append(documentList, missDocumentList...)
}

// attributesJSON is documents.attributes of attrs. The column is JSON NOT
// NULL: a document without attributes (an Ogg file that is no voice
// message and has no file name, dfs.uploadDocumentFileV2) is an empty
// array, never "", which MySQL refuses.
func attributesJSON(attrs []*mtproto.DocumentAttribute) (string, error) {
	if len(attrs) == 0 {
		return "[]", nil
	}
	b, err := jsonx.Marshal(attrs)
	if err != nil {
		return "", err
	}
	return hack.String(b), nil
}

func (m *Dao) SaveDocumentV2(ctx context.Context, fileName string, document *mtproto.Document) {
	aStr, err := attributesJSON(document.GetAttributes())
	if err != nil {
		logx.WithContext(ctx).Errorf("SaveDocumentV2(%d) - attributes: %v", document.GetId(), err)
		return
	}

	data := &dataobject.DocumentsDO{
		DocumentId:       document.Id,
		AccessHash:       document.AccessHash,
		DcId:             document.DcId,
		FilePath:         fmt.Sprintf("%d.dat", document.Id),
		FileSize:         document.GetFixedSize(), // TODO: check
		UploadedFileName: fileName,
		Ext:              getFileExtName(fileName),
		MimeType:         document.MimeType,
		ThumbId:          0,
		VideoThumbId:     0,
		Version:          0,
		Attributes:       aStr,
		Date2:            int64(document.Date),
	}
	if len(document.GetThumbs()) > 0 {
		data.ThumbId = document.Id
	}
	if len(document.GetVideoThumbs()) > 0 {
		data.VideoThumbId = document.Id
	}

	data.Id, _, _ = m.DocumentsDAO.Insert(ctx, data)
	return
}

// ImportDocument stores a document made by dfs.importDocument (task 024):
// its thumbnails first, the document last, so that a document is never
// found without them. Unlike SaveDocumentV2 every error is returned.
func (m *Dao) ImportDocument(ctx context.Context, fileName string, document *mtproto.Document) error {
	// An id kept from elsewhere (dfs.importDocument) may not be one a
	// document already has.
	old, err := m.DocumentsDAO.SelectByDocumentId(ctx, document.GetId())
	if err != nil {
		return err
	}
	if old != nil {
		return ErrDocumentExists
	}
	attributes, err := attributesJSON(document.GetAttributes())
	if err != nil {
		return err
	}
	do := &dataobject.DocumentsDO{
		DocumentId:       document.GetId(),
		AccessHash:       document.GetAccessHash(),
		DcId:             document.GetDcId(),
		FilePath:         fmt.Sprintf("%d.dat", document.GetId()),
		FileSize:         document.GetSize2_INT64(),
		UploadedFileName: fileName,
		Ext:              getFileExtName(fileName),
		MimeType:         document.GetMimeType(),
		Attributes:       attributes,
		Date2:            int64(document.GetDate()),
	}
	if len(document.GetThumbs()) > 0 {
		if err := m.SavePhotoSizeV2(ctx, document.GetId(), document.GetThumbs()); err != nil {
			return err
		}
		do.ThumbId = document.GetId()
	}
	if len(document.GetVideoThumbs()) > 0 {
		if err := m.SaveVideoSizeV2(ctx, document.GetId(), document.GetVideoThumbs()); err != nil {
			return err
		}
		do.VideoThumbId = document.GetId()
	}
	_, _, err = m.DocumentsDAO.Insert(ctx, do)
	return err
}

// ErrDocumentExists is a document to import whose id a stored one has.
var ErrDocumentExists = errors.New("media: a document with this id exists")
