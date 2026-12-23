/*
 * WARNING! All changes made in this file will be lost!
 * Created from 'scheme.tl' by 'mtprotoc'
 *
 * Copyright (c) 2025-present,  Teamgram Authors.
 *  All rights reserved.
 *
 * Author: Benqi (wubenqi@gmail.com)
 */

// ConstructorList
// RequestList

package dfs

import (
	"fmt"

	"github.com/teamgram/proto/mtproto"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

//////////////////////////////////////////////////////////////////////////////////////////

var _ *wrapperspb.Int32Value
var _ *mtproto.Bool
var _ fmt.Stringer

var clazzIdRegisters2 = map[int32]func() mtproto.TLObject{
	// Constructor

	// Method
	440942855: func() mtproto.TLObject { // 0x1a484107
		return &TLDfsWriteFilePartData{
			Constructor: 440942855,
		}
	},
	605082018: func() mtproto.TLObject { // 0x2410d1a2
		return &TLDfsUploadPhotoFileV2{
			Constructor: 605082018,
		}
	},
	-2027744296: func() mtproto.TLObject { // 0x872313d8
		return &TLDfsUploadProfilePhotoFileV2{
			Constructor: -2027744296,
		}
	},
	2043921699: func() mtproto.TLObject { // 0x79d3c523
		return &TLDfsUploadEncryptedFileV2{
			Constructor: 2043921699,
		}
	},
	-692064706: func() mtproto.TLObject { // 0xd6bfee3e
		return &TLDfsDownloadFile{
			Constructor: -692064706,
		}
	},
	1983081911: func() mtproto.TLObject { // 0x76336db7
		return &TLDfsUploadDocumentFileV2{
			Constructor: 1983081911,
		}
	},
	1103416576: func() mtproto.TLObject { // 0x41c4cd00
		return &TLDfsUploadGifDocumentMedia{
			Constructor: 1103416576,
		}
	},
	-1566246888: func() mtproto.TLObject { // 0xa2a4f818
		return &TLDfsUploadMp4DocumentMedia{
			Constructor: -1566246888,
		}
	},
	-1046081450: func() mtproto.TLObject { // 0xc1a61056
		return &TLDfsUploadWallPaperFile{
			Constructor: -1046081450,
		}
	},
	-559525993: func() mtproto.TLObject { // 0xdea64f97
		return &TLDfsUploadThemeFile{
			Constructor: -559525993,
		}
	},
	45335985: func() mtproto.TLObject { // 0x2b3c5b1
		return &TLDfsUploadRingtoneFile{
			Constructor: 45335985,
		}
	},
	-1549129612: func() mtproto.TLObject { // 0xa3aa2874
		return &TLDfsUploadedProfilePhoto{
			Constructor: -1549129612,
		}
	},
	-912818358: func() mtproto.TLObject { // 0xc9977f4a pluma: task 024
		return &TLDfsImportDocument{
			Constructor: -912818358,
		}
	},
	-137863533: func() mtproto.TLObject { // 0xf7c85e93 pluma: task 135
		return &TLDfsDownloadMusicFile{
			Constructor: -137863533,
		}
	},
	-2005066713: func() mtproto.TLObject { // 0x887d1c27 pluma: task 157
		return &TLDfsReadUploadedFile{
			Constructor: -2005066713,
		}
	},
}

func NewTLObjectByClassID(classId int32) mtproto.TLObject {
	f, ok := clazzIdRegisters2[classId]
	if !ok {
		return nil
	}
	return f()
}

func CheckClassID(classId int32) (ok bool) {
	_, ok = clazzIdRegisters2[classId]
	return
}

//----------------------------------------------------------------------------------------------------------------

//----------------------------------------------------------------------------------------------------------------
// TLDfsWriteFilePartData
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsWriteFilePartData) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0x1a484107:
		x.UInt(0x1a484107)

		// set flags
		var flags uint32 = 0

		if m.GetBig() == true {
			flags |= 1 << 0
		}
		if m.GetFileTotalParts() != nil {
			flags |= 1 << 1
		}

		x.UInt(flags)

		// flags Debug by @benqi
		x.Long(m.GetCreator())
		x.Long(m.GetFileId())
		x.Int(m.GetFilePart())
		x.StringBytes(m.GetBytes())
		if m.GetFileTotalParts() != nil {
			x.Int(m.GetFileTotalParts().Value)
		}

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsWriteFilePartData) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsWriteFilePartData) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0x1a484107:

		flags := dBuf.UInt()
		_ = flags

		// flags Debug by @benqi
		m.Creator = dBuf.Long()
		m.FileId = dBuf.Long()
		m.FilePart = dBuf.Int()
		m.Bytes = dBuf.StringBytes()
		if (flags & (1 << 0)) != 0 {
			m.Big = true
		}
		if (flags & (1 << 1)) != 0 {
			m.FileTotalParts = &wrapperspb.Int32Value{Value: dBuf.Int()}
		}

		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}

// TLDfsUploadPhotoFileV2
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsUploadPhotoFileV2) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0x2410d1a2:
		x.UInt(0x2410d1a2)

		// no flags

		x.Long(m.GetCreator())
		m.GetFile().Encode(x, layer)

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsUploadPhotoFileV2) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsUploadPhotoFileV2) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0x2410d1a2:

		// not has flags

		m.Creator = dBuf.Long()

		m2 := &mtproto.InputFile{}
		m2.Decode(dBuf)
		m.File = m2

		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}

// TLDfsUploadProfilePhotoFileV2
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsUploadProfilePhotoFileV2) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0x872313d8:
		x.UInt(0x872313d8)

		// set flags
		var flags uint32 = 0

		if m.GetFile() != nil {
			flags |= 1 << 0
		}
		if m.GetVideo() != nil {
			flags |= 1 << 1
		}
		if m.GetVideoStartTs() != nil {
			flags |= 1 << 2
		}
		if m.GetVideoEmojiMarkup() != nil {
			flags |= 1 << 4
		}

		x.UInt(flags)

		// flags Debug by @benqi
		x.Long(m.GetCreator())
		if m.GetFile() != nil {
			m.GetFile().Encode(x, layer)
		}

		if m.GetVideo() != nil {
			m.GetVideo().Encode(x, layer)
		}

		if m.GetVideoStartTs() != nil {
			x.Double(m.GetVideoStartTs().Value)
		}

		if m.GetVideoEmojiMarkup() != nil {
			m.GetVideoEmojiMarkup().Encode(x, layer)
		}

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsUploadProfilePhotoFileV2) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsUploadProfilePhotoFileV2) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0x872313d8:

		flags := dBuf.UInt()
		_ = flags

		// flags Debug by @benqi
		m.Creator = dBuf.Long()
		if (flags & (1 << 0)) != 0 {
			m3 := &mtproto.InputFile{}
			m3.Decode(dBuf)
			m.File = m3
		}
		if (flags & (1 << 1)) != 0 {
			m4 := &mtproto.InputFile{}
			m4.Decode(dBuf)
			m.Video = m4
		}
		if (flags & (1 << 2)) != 0 {
			m.VideoStartTs = &wrapperspb.DoubleValue{Value: dBuf.Double()}
		}

		if (flags & (1 << 4)) != 0 {
			m6 := &mtproto.VideoSize{}
			m6.Decode(dBuf)
			m.VideoEmojiMarkup = m6
		}
		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}

// TLDfsUploadEncryptedFileV2
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsUploadEncryptedFileV2) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0x79d3c523:
		x.UInt(0x79d3c523)

		// no flags

		x.Long(m.GetCreator())
		m.GetFile().Encode(x, layer)

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsUploadEncryptedFileV2) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsUploadEncryptedFileV2) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0x79d3c523:

		// not has flags

		m.Creator = dBuf.Long()

		m2 := &mtproto.InputEncryptedFile{}
		m2.Decode(dBuf)
		m.File = m2

		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}

// TLDfsDownloadFile
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsDownloadFile) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0xd6bfee3e:
		x.UInt(0xd6bfee3e)

		// no flags

		m.GetLocation().Encode(x, layer)
		x.Long(m.GetOffset())
		x.Int(m.GetLimit())

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsDownloadFile) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsDownloadFile) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0xd6bfee3e:

		// not has flags

		m1 := &mtproto.InputFileLocation{}
		m1.Decode(dBuf)
		m.Location = m1

		m.Offset = dBuf.Long()
		m.Limit = dBuf.Int()
		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}

// TLDfsUploadDocumentFileV2
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsUploadDocumentFileV2) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0x76336db7:
		x.UInt(0x76336db7)

		// no flags

		x.Long(m.GetCreator())
		m.GetMedia().Encode(x, layer)

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsUploadDocumentFileV2) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsUploadDocumentFileV2) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0x76336db7:

		// not has flags

		m.Creator = dBuf.Long()

		m2 := &mtproto.InputMedia{}
		m2.Decode(dBuf)
		m.Media = m2

		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}

// TLDfsUploadGifDocumentMedia
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsUploadGifDocumentMedia) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0x41c4cd00:
		x.UInt(0x41c4cd00)

		// no flags

		x.Long(m.GetCreator())
		m.GetMedia().Encode(x, layer)

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsUploadGifDocumentMedia) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsUploadGifDocumentMedia) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0x41c4cd00:

		// not has flags

		m.Creator = dBuf.Long()

		m2 := &mtproto.InputMedia{}
		m2.Decode(dBuf)
		m.Media = m2

		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}

// TLDfsUploadMp4DocumentMedia
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsUploadMp4DocumentMedia) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0xa2a4f818:
		x.UInt(0xa2a4f818)

		// no flags

		x.Long(m.GetCreator())
		m.GetMedia().Encode(x, layer)

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsUploadMp4DocumentMedia) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsUploadMp4DocumentMedia) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0xa2a4f818:

		// not has flags

		m.Creator = dBuf.Long()

		m2 := &mtproto.InputMedia{}
		m2.Decode(dBuf)
		m.Media = m2

		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}

// TLDfsUploadWallPaperFile
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsUploadWallPaperFile) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0xc1a61056:
		x.UInt(0xc1a61056)

		// no flags

		x.Long(m.GetCreator())
		m.GetFile().Encode(x, layer)
		x.String(m.GetMimeType())
		m.GetAdmin().Encode(x, layer)

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsUploadWallPaperFile) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsUploadWallPaperFile) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0xc1a61056:

		// not has flags

		m.Creator = dBuf.Long()

		m2 := &mtproto.InputFile{}
		m2.Decode(dBuf)
		m.File = m2

		m.MimeType = dBuf.String()

		m4 := &mtproto.Bool{}
		m4.Decode(dBuf)
		m.Admin = m4

		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}

// TLDfsUploadThemeFile
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsUploadThemeFile) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0xdea64f97:
		x.UInt(0xdea64f97)

		// set flags
		var flags uint32 = 0

		if m.GetThumb() != nil {
			flags |= 1 << 0
		}

		x.UInt(flags)

		// flags Debug by @benqi
		x.Long(m.GetCreator())
		m.GetFile().Encode(x, layer)
		if m.GetThumb() != nil {
			m.GetThumb().Encode(x, layer)
		}

		x.String(m.GetMimeType())
		x.String(m.GetFileName())

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsUploadThemeFile) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsUploadThemeFile) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0xdea64f97:

		flags := dBuf.UInt()
		_ = flags

		// flags Debug by @benqi
		m.Creator = dBuf.Long()

		m3 := &mtproto.InputFile{}
		m3.Decode(dBuf)
		m.File = m3

		if (flags & (1 << 0)) != 0 {
			m4 := &mtproto.InputFile{}
			m4.Decode(dBuf)
			m.Thumb = m4
		}
		m.MimeType = dBuf.String()
		m.FileName = dBuf.String()
		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}

// TLDfsUploadRingtoneFile
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsUploadRingtoneFile) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0x2b3c5b1:
		x.UInt(0x2b3c5b1)

		// no flags

		x.Long(m.GetCreator())
		m.GetFile().Encode(x, layer)
		x.String(m.GetMimeType())
		x.String(m.GetFileName())

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsUploadRingtoneFile) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsUploadRingtoneFile) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0x2b3c5b1:

		// not has flags

		m.Creator = dBuf.Long()

		m2 := &mtproto.InputFile{}
		m2.Decode(dBuf)
		m.File = m2

		m.MimeType = dBuf.String()
		m.FileName = dBuf.String()
		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}

// TLDfsUploadedProfilePhoto
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsUploadedProfilePhoto) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0xa3aa2874:
		x.UInt(0xa3aa2874)

		// no flags

		x.Long(m.GetCreator())
		x.Long(m.GetPhotoId())

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsUploadedProfilePhoto) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsUploadedProfilePhoto) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0xa3aa2874:

		// not has flags

		m.Creator = dBuf.Long()
		m.PhotoId = dBuf.Long()
		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}

// TLDfsImportDocument (pluma: task 024)
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsImportDocument) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0xc9977f4a:
		x.UInt(0xc9977f4a)

		// no flags

		x.Long(m.GetCreator())
		x.Long(m.GetId())
		x.Int(m.GetDate())
		x.String(m.GetMimeType())
		m.GetFile().Encode(x, layer)

		x.Int(int32(mtproto.CRC32_vector))
		x.Int(int32(len(m.GetThumbs())))
		for _, v := range m.GetThumbs() {
			v.Encode(x, layer)
		}

		x.Int(int32(mtproto.CRC32_vector))
		x.Int(int32(len(m.GetThumbFiles())))
		for _, v := range m.GetThumbFiles() {
			v.Encode(x, layer)
		}

		x.Int(int32(mtproto.CRC32_vector))
		x.Int(int32(len(m.GetVideoThumbs())))
		for _, v := range m.GetVideoThumbs() {
			v.Encode(x, layer)
		}

		x.Int(int32(mtproto.CRC32_vector))
		x.Int(int32(len(m.GetAttributes())))
		for _, v := range m.GetAttributes() {
			v.Encode(x, layer)
		}

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsImportDocument) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsImportDocument) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0xc9977f4a:

		// not has flags

		m.Creator = dBuf.Long()
		m.Id = dBuf.Long()
		m.Date = dBuf.Int()
		m.MimeType = dBuf.String()

		m4 := &mtproto.InputFile{}
		m4.Decode(dBuf)
		m.File = m4

		c5 := dBuf.Int()
		if c5 != int32(mtproto.CRC32_vector) {
			return fmt.Errorf("invalid mtproto.CRC32_vector, c%d: %d", 5, c5)
		}
		l5 := dBuf.Int()
		v5 := make([]*mtproto.PhotoSize, l5)
		for i := int32(0); i < l5; i++ {
			v5[i] = &mtproto.PhotoSize{}
			v5[i].Decode(dBuf)
		}
		m.Thumbs = v5

		c6 := dBuf.Int()
		if c6 != int32(mtproto.CRC32_vector) {
			return fmt.Errorf("invalid mtproto.CRC32_vector, c%d: %d", 6, c6)
		}
		l6 := dBuf.Int()
		v6 := make([]*mtproto.InputFile, l6)
		for i := int32(0); i < l6; i++ {
			v6[i] = &mtproto.InputFile{}
			v6[i].Decode(dBuf)
		}
		m.ThumbFiles = v6

		c7 := dBuf.Int()
		if c7 != int32(mtproto.CRC32_vector) {
			return fmt.Errorf("invalid mtproto.CRC32_vector, c%d: %d", 7, c7)
		}
		l7 := dBuf.Int()
		v7 := make([]*mtproto.VideoSize, l7)
		for i := int32(0); i < l7; i++ {
			v7[i] = &mtproto.VideoSize{}
			v7[i].Decode(dBuf)
		}
		m.VideoThumbs = v7

		c8 := dBuf.Int()
		if c8 != int32(mtproto.CRC32_vector) {
			return fmt.Errorf("invalid mtproto.CRC32_vector, c%d: %d", 8, c8)
		}
		l8 := dBuf.Int()
		v8 := make([]*mtproto.DocumentAttribute, l8)
		for i := int32(0); i < l8; i++ {
			v8[i] = &mtproto.DocumentAttribute{}
			v8[i].Decode(dBuf)
		}
		m.Attributes = v8

		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}

// TLDfsDownloadMusicFile (pluma: task 135)
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsDownloadMusicFile) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0xf7c85e93:
		x.UInt(0xf7c85e93)

		// no flags

		x.String(m.GetPath())
		x.Long(m.GetSize())
		x.Long(m.GetOffset())
		x.Int(m.GetLimit())

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsDownloadMusicFile) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsDownloadMusicFile) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0xf7c85e93:

		// not has flags

		m.Path = dBuf.String()
		m.Size = dBuf.Long()
		m.Offset = dBuf.Long()
		m.Limit = dBuf.Int()
		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}

// TLDfsReadUploadedFile (pluma: task 157)
///////////////////////////////////////////////////////////////////////////////

func (m *TLDfsReadUploadedFile) Encode(x *mtproto.EncodeBuf, layer int32) error {
	switch uint32(m.Constructor) {
	case 0x887d1c27:
		x.UInt(0x887d1c27)

		// no flags

		x.Long(m.GetCreator())
		if err := m.GetFile().Encode(x, layer); err != nil {
			return err
		}
		x.Long(m.GetOffset())
		x.Int(m.GetLimit())

	default:
		// log.Errorf("")
	}

	return nil
}

func (m *TLDfsReadUploadedFile) CalcByteSize(layer int32) int {
	return 0
}

func (m *TLDfsReadUploadedFile) Decode(dBuf *mtproto.DecodeBuf) error {
	switch uint32(m.Constructor) {
	case 0x887d1c27:

		// not has flags

		m.Creator = dBuf.Long()
		m.File = &mtproto.InputFile{}
		if err := m.File.Decode(dBuf); err != nil {
			return err
		}
		m.Offset = dBuf.Long()
		m.Limit = dBuf.Int()
		return dBuf.GetError()

	default:
		// log.Errorf("")
	}
	return dBuf.GetError()
}
