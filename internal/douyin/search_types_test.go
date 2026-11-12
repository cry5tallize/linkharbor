package douyin

import (
	"encoding/json"
	"testing"
)

func TestSearchGeneralDecode(t *testing.T) {
	data := []byte(`{
		"status_code":0,
		"cursor":10,
		"has_more":1,
		"guide_search_words":[{"id":"7","word":"w","type":"recom","query_id":"8"}],
		"data":[
			{"type":1,"doc_type":153,"card_unique_name":"video","aweme_info":{
				"aweme_id":"1","desc":"v","media_type":4,
				"statistics":{"digg_count":10},"video":{"format":"dash"}
			}},
			{"type":4,"doc_type":150,"card_unique_name":"user","user_list":[
				{"user_info":{"uid":"2","nickname":"u","follower_count":3}}
			]},
			{"type":6,"doc_type":108,"card_unique_name":"related_word",
			 "card_info":{"pos":2,"first_pos":2,"index":0,"fingerprint":"f"},
			 "related_word_list":[{"related_word":"r","rand_num":1}]},
			{"type":22,"doc_type":105,"card_unique_name":"aladdin_music","music":{
				"title":"榜","doc_id":9,
				"music_list":[{"name":"热歌榜","music":[{"id":5,"id_str":"5","title":"s","author":"a"}],"music_ids":[5,6]}]
			}}
		]
	}`)
	var result SearchGeneralResult
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Data) != 4 || len(result.GuideSearchWords) != 1 {
		t.Fatalf("data=%d guide=%d", len(result.Data), len(result.GuideSearchWords))
	}
	if result.GuideSearchWords[0].Word != "w" {
		t.Fatalf("guide word = %q", result.GuideSearchWords[0].Word)
	}

	video := result.Data[0].AwemeInfo
	if video == nil || string(video.AwemeID) != "1" || video.Desc != "v" || video.MediaType.Int64() != 4 {
		t.Fatalf("unexpected video card: %+v", video)
	}
	if video.Statistics == nil || video.Statistics.DiggCount.Int64() != 10 || video.Video.Format != "dash" {
		t.Fatalf("unexpected video nested: %+v", video)
	}

	userCard := result.Data[1]
	if len(userCard.UserList) != 1 || userCard.UserList[0].UserInfo == nil ||
		userCard.UserList[0].UserInfo.Nickname != "u" ||
		userCard.UserList[0].UserInfo.FollowerCount.Int64() != 3 {
		t.Fatalf("unexpected user card: %+v", userCard)
	}

	related := result.Data[2]
	if related.CardInfo == nil || related.CardInfo.Pos.Int64() != 2 ||
		len(related.RelatedWordList) != 1 || related.RelatedWordList[0].RelatedWord != "r" {
		t.Fatalf("unexpected related card: %+v", related)
	}

	musicCard := result.Data[3].Music
	if musicCard == nil || musicCard.Title != "榜" || musicCard.DocID.String() != "9" ||
		len(musicCard.MusicList) != 1 || len(musicCard.MusicList[0].Music) != 1 {
		t.Fatalf("unexpected music card: %+v", musicCard)
	}
	if musicCard.MusicList[0].Music[0].IDStr != "5" || len(musicCard.MusicList[0].MusicIDs) != 2 {
		t.Fatalf("unexpected music group: %+v", musicCard.MusicList[0])
	}
}

func TestSearchUserDecode(t *testing.T) {
	data := []byte(`{
		"status_code":0,
		"cursor":25,
		"has_more":1,
		"myself_user_id":"999",
		"input_keyword":"kw",
		"user_list":[{
			"position":1,
			"is_red_uniqueid":true,
			"user_info":{
				"uid":"2","short_id":"3","nickname":"u","sec_uid":"SEC",
				"follower_count":4,"total_favorited":5,
				"versatile_display":"抖音号：u","account_cert_info":"{}",
				"room_id":6,"room_id_str":"6","room_data":"rd"
			}
		}]
	}`)
	var result SearchUserResult
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if result.MyselfUserID.String() != "999" || result.InputKeyword != "kw" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(result.UserList) != 1 {
		t.Fatalf("user list = %d", len(result.UserList))
	}
	item := result.UserList[0]
	if !item.IsRedUniqueID.Bool() || item.Position.Int64() != 1 || item.UserInfo == nil {
		t.Fatalf("unexpected item: %+v", item)
	}
	u := item.UserInfo
	if string(u.UID) != "2" || u.SecUID != "SEC" || u.Nickname != "u" {
		t.Fatalf("unexpected user: %+v", u)
	}
	if u.FollowerCount.Int64() != 4 || u.TotalFavorited.Int64() != 5 || string(u.RoomID) != "6" {
		t.Fatalf("unexpected counts: %+v", u)
	}
	if u.VersatileDisplay != "抖音号：u" || u.AccountCertInfo != "{}" || u.RoomData != "rd" {
		t.Fatalf("unexpected extra user fields: %+v", u)
	}
}

func TestSearchLiveDecode(t *testing.T) {
	data := []byte(`{
		"status_code":0,
		"has_more":0,
		"data":[{
			"type":1,
			"lives":{
				"aweme_id":"1",
				"author":{"nickname":"n"},
				"is_life_item":true,
				"room_paid_type":2,
				"rawdata":"{\"id\":123,\"title\":\"room\",\"user_count\":4,\"like_count\":5,\"owner_user_id\":6,\"cover\":{\"url_list\":[\"https://c/1.jpg\"]},\"owner\":{\"id\":7,\"nickname\":\"n\",\"sec_uid\":\"S\"},\"search_id\":8,\"stream_url\":{\"default_resolution\":\"FULL_HD1\"}}"
			}
		}]
	}`)
	var result SearchLiveResult
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Data) != 1 || result.Data[0].Lives == nil {
		t.Fatalf("unexpected data: %+v", result.Data)
	}
	lives := result.Data[0].Lives
	if string(lives.AwemeID) != "1" || !lives.IsLifeItem.Bool() || lives.RoomPaidType.Int64() != 2 {
		t.Fatalf("unexpected lives: %+v", lives)
	}
	room, err := lives.ParseLiveRoom()
	if err != nil {
		t.Fatal(err)
	}
	if room.Title != "room" || room.UserCount.Int64() != 4 || room.LikeCount.Int64() != 5 {
		t.Fatalf("unexpected room: %+v", room)
	}
	if room.ID.String() != "123" || room.OwnerUserID.String() != "6" || room.SearchID.String() != "8" {
		t.Fatalf("unexpected room ids: %+v", room)
	}
	if room.Owner == nil || room.Owner.Nickname != "n" || room.Owner.SecUID != "S" {
		t.Fatalf("unexpected owner: %+v", room.Owner)
	}
	if room.Cover == nil || room.Cover.URLList[0] != "https://c/1.jpg" {
		t.Fatalf("unexpected cover: %+v", room.Cover)
	}
}
