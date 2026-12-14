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

// Package clientmodels keeps the models the clients run themselves (task
// 121): speech recognition (messages.getTranscriptionModels, layer 234) and
// the recovery of lost sound in calls (messages.getVoipModels, layer 235).
// The clients download them from the server as documents.
package clientmodels

// File is a file of the manifest: where it comes from, whole and checked.
type File struct {
	Kind       Kind
	Line       string
	MinVersion int32
	Languages  []string // as Telegram lists a line's own languages
	URL        string
	Name       string
	Size       int64
	SHA256     string
}

// The sources at fixed commits. tinyasr and its models are GPL-3.0-or-later,
// Silero VAD is MIT, the weights of Opus are BSD-3-Clause.
const (
	tinyasr1 = "https://raw.githubusercontent.com/dkaraush/tinyasr/d5736610baae3a91e4373e990dd4f6731240cfa8/models/" // library version 1: the macOS app
	tinyasr6 = "https://raw.githubusercontent.com/dkaraush/tinyasr/e034289132667fa8e87dd8d474a4dc59d447b2dc/models/" // version 6: the last with Silero VAD 5
	tinyasr7 = "https://raw.githubusercontent.com/dkaraush/tinyasr/074a32767c4e9a1088355399156372b38ee09354/models/" // version 7
	tinyasr9 = "https://raw.githubusercontent.com/dkaraush/tinyasr/b7f4825ec109cfa681f408c26cffec82300fdfd8/models/" // version 9: Zapformer models, tinypar
	tweb     = "https://raw.githubusercontent.com/morethanwords/tweb/381004d5489782bc90fc5e2f024588e17fbe0e88/src/vendor/opus-dred/"
)

// Manifest lists the lines in the order of the answer, each with its files by
// the first version of the client's library that reads them. Android 13.4.6
// asks with 9 (13.4.5 with 8, 13.4.1 to 13.4.4 with 7), iOS 13.5 and Desktop
// 7.5 with 6, the macOS app with 1; its call captions load the same files
// with a version 3 library. Silero VAD 6 is read from version 7 on, tinypar
// from 8. The Zapformer models are TZF7 files like version 7's, but only
// version 9 reads them.
var Manifest = []File{
	{Speech, "lid", 1, []string{"tinylid"}, tinyasr7 + "tinylid.bin.gz", "tinylid.bin.gz", 3873157, "bdbe2aa4284e50a3e925e9d691288dfc1a5e30ae17a4239683029a191ba773c5"},
	{Speech, "vad", 1, []string{"silero-vad"}, tinyasr6 + "silero_vad.onnx.gz", "silero_vad.onnx.gz", 1945092, "cf8770c9376f65ffb8c6667bbca0edb993d9768902b3a0200b1041bcb16adaa4"},
	{Speech, "vad", 7, []string{"silero-vad"}, tinyasr7 + "silero_vad.onnx.gz", "silero_vad.onnx.gz", 1936861, "4f4fd094f7d05a852d037c5c190c91fd2c0b87047f4f788da63ad7322e7fbc13"},
	{Speech, "par", 8, []string{"tinypar"}, tinyasr9 + "tinypar.tpar.gz", "tinypar.tpar.gz", 714848, "e8b35212b43fd673de7fd86ced813fe44a2b126132a52b1c394d227e04917f4c"},
	{Speech, "en-ru-uk", 1, []string{"en", "ru", "uk"}, tinyasr1 + "en-ru-uk.tzf.gz", "en-ru-uk.tzf.gz", 33400924, "76218281aa7418863a3821e382d39fc2adb93207bd6bf1741872710109e4e90a"},
	{Speech, "en-ru-uk", 3, []string{"en", "ru", "uk"}, tinyasr7 + "en-ru-uk.tzf.gz", "en-ru-uk.tzf.gz", 33400935, "5215d4e6c90b9c119f1267862d83833ba5b6ea9c28c5df4ebefe4265e26f2f53"},
	{Speech, "es-it-pt", 1, []string{"es", "it", "pt"}, tinyasr1 + "en-es-it-pt.tzf.gz", "en-es-it-pt.tzf.gz", 32201827, "ef230920b71bf9793e227976e817c117548c576ac3352672fd4cf6f232da2160"},
	{Speech, "es-it-pt", 3, []string{"es", "it", "pt"}, tinyasr7 + "en-es-it-pt.tzf.gz", "en-es-it-pt.tzf.gz", 32201841, "7f2dcfcf16abd076769291aff538afa48ae08697c1ec69b90c7b9896f28b2e20"},
	{Speech, "fr-de", 5, []string{"fr", "de"}, tinyasr7 + "fr-de.tzf.gz", "fr-de.tzf.gz", 32274593, "bad824503ae2250abab9004e36e863746e540209e01200a2294314e185a6b226"},
	{Speech, "pl-cs-sk", 6, []string{"pl", "cs", "sk"}, tinyasr7 + "pl-cs-sk.tzf.gz", "pl-cs-sk.tzf.gz", 31813790, "571550b959e5214de3d8426db75cf108eda63bb532795200c32f0838fbb91849"},
	{Speech, "uz", 1, []string{"uz"}, tinyasr1 + "en-ru-uz.tzf.gz", "en-ru-uz.tzf.gz", 31070412, "54a7059ac81a1f0a5f2bb1967fb56600673e56252efb5a0b904b4b7d4e9fd07a"},
	{Speech, "uz", 3, []string{"uz-Latn", "uz-Latin-Russian", "uz-Cyrl"}, tinyasr7 + "uz.tzf.gz", "uz.tzf.gz", 34192850, "525696fb30a35ca5adb5615faec55553f451b9c2aa5401b33fa15bec2ae833b6"},
	{Speech, "tr-az", 4, []string{"tr", "az"}, tinyasr7 + "tr-az.tzf.gz", "tr-az.tzf.gz", 31313514, "84120b4649fa4d0d44888ef149d03cac9e4cdfd895d3dd17739f07cc63c85f67"},
	{Speech, "ar", 4, []string{"ar"}, tinyasr6 + "ar.tzf.gz", "ar.tzf.gz", 31301696, "89858e8d711c3f4edf6b4d48c66a17404b4a228ae5a8c9cf984d7fb44469aaa1"},
	{Speech, "ar", 7, []string{"ar"}, tinyasr7 + "ar.tzf.gz", "ar.tzf.gz", 31288207, "5fe1ead077de58c3ad899b9ca8f25bf64797872ca8f8a380d41a8ed927e8cbb4"},
	{Speech, "fa", 1, []string{"fa"}, tinyasr1 + "en-fa.tzf.gz", "en-fa.tzf.gz", 30111618, "ea568825aa9a1defc0554174779e918f08976886a6400fd3a9a4635bda14964f"},
	{Speech, "fa", 3, []string{"fa"}, tinyasr7 + "en-fa.tzf.gz", "en-fa.tzf.gz", 30111631, "026ec5da9f9eede7619f2c18e1fe2766a389dd6368f998572d2edc7cb9e36411"},
	{Speech, "hi-mr-ur", 6, []string{"hi", "hi-Deva", "mr", "mr-Deva", "ur"}, tinyasr7 + "hi-mr-ur.tzf.gz", "hi-mr-ur.tzf.gz", 31845599, "5f537351717b1770462a9d5b5c073e02a8f861b7610afcf517f7b7127cff3840"},
	{Speech, "zh", 6, []string{"zh-Hans", "zh-Hant"}, tinyasr7 + "zh.tzf.gz", "zh.tzf.gz", 37248441, "5c381dab6ed388ac485c957835e3fe0d67edaebf00c98163b0666dabab478eea"},
	{Speech, "id-ms", 4, []string{"id", "ms"}, tinyasr7 + "id-ms.tzf.gz", "id-ms.tzf.gz", 31307751, "6182c427226c7ac59e92690fb86cde8414eba8ecb41af1d048bfb19d0e552756"},
	{Speech, "km", 1, []string{"km"}, tinyasr1 + "en-km.tzf.gz", "en-km.tzf.gz", 30127681, "7c3ee314d4b31cac965ad04450938e8aee5e630bd1884806d20b191c2a2f71e2"},
	{Speech, "km", 3, []string{"km"}, tinyasr7 + "en-km.tzf.gz", "en-km.tzf.gz", 30127841, "3c967ecf85208ef859f8610084df306b844f01a82f072aeda1413f960774d590"},
	// The lines of version 9 list the file's own codes: Telegram's lists for
	// them are not known.
	{Speech, "bg-sr-hr-bs-sl-mk", 9, []string{"bg", "sr", "sr_latn", "hr", "bs", "sl", "mk"}, tinyasr9 + "bg-sr-hr-bs-sl-mk.tzf.gz", "bg-sr-hr-bs-sl-mk.tzf.gz", 36792926, "633afa5ce0d5f8395bf340c40d74135e8c688e9039d7a29b2f3793ceb1fe55a9"},
	{Speech, "ko", 9, []string{"ko"}, tinyasr9 + "ko.tzf.gz", "ko.tzf.gz", 37771646, "90628502ceb88b0d06f7d47a0d01f2a2c5be7ff5df940050c8a58837396a24f0"},
	{Speech, "vi", 9, []string{"vi"}, tinyasr9 + "vi.tzf.gz", "vi.tzf.gz", 36794081, "3181dd5e2382c447fb09e204b90dd43f5cf93d44dab32ee20bb2b162cee139bb"},
	{Speech, "nl-sv-no-da-is-af", 9, []string{"nl", "sv", "no-Bokmål", "no-Nynorsk", "da", "is", "af"}, tinyasr9 + "nl-sv-no-da-is-af.tzf.gz", "nl-sv-no-da-is-af.tzf.gz", 38278216, "f3953e13b986071c11fc333ae6d9ca973fc0a67e9364fb5203e4ac7082e8d234"},
	{Speech, "ja", 9, []string{"ja", "ja-Hira", "ja-Kana"}, tinyasr9 + "ja.tzf.gz", "ja.tzf.gz", 38764152, "a45ae9ceefd835f445129186d305162ee40a2c7603b2c8bd762e4a51cbb303d7"},
	{Voip, "opus-dred", 1, nil, tweb + "weights.bin", "opus-dnn-weights.bin", 1998208, "f4aed08a74ad36089194989e17514f0d9cd17ecde4d5c866470ea764387a84c8"},
}
