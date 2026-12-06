package btelegram

import (
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/Better-Bridge/betterbridge/bridge/helper"
	"github.com/gotd/td/tg"
	"github.com/stretchr/testify/assert"
)

const testMediaServer = "https://media.example"

func TestAvatarLocation(t *testing.T) {
	e := testEntities()
	e.Users[testUserID].Photo = &tg.UserProfilePhoto{PhotoID: 11}
	e.Users[testUserID].SetAccessHash(12)
	e.Channels[testChannelID].Photo = &tg.ChatPhoto{PhotoID: 21}
	e.Channels[testChannelID].SetAccessHash(22)

	location, ok := avatarLocation(e, testMessage(&tg.PeerChannel{ChannelID: testChannelID},
		&tg.PeerUser{UserID: testUserID}, "hi"))
	if assert.True(t, ok, "a user's photo") {
		assert.Equal(t, &tg.InputPeerPhotoFileLocation{
			Peer: &tg.InputPeerUser{UserID: testUserID, AccessHash: 12}, PhotoID: 11,
		}, location)
	}

	location, ok = avatarLocation(e, testMessage(&tg.PeerChannel{ChannelID: testChannelID}, nil, "hi"))
	if assert.True(t, ok, "a channel post has the channel's photo") {
		assert.Equal(t, &tg.InputPeerPhotoFileLocation{
			Peer: &tg.InputPeerChannel{ChannelID: testChannelID, AccessHash: 22}, PhotoID: 21,
		}, location)
	}

	_, ok = avatarLocation(testEntities(), testMessage(&tg.PeerChannel{ChannelID: testChannelID},
		&tg.PeerUser{UserID: testUserID}, "hi"))
	assert.False(t, ok, "no photo")
}

func TestAvatarURL(t *testing.T) {
	general := &config.Protocol{MediaServerDownload: testMediaServer}

	for _, id := range []string{"7", "-1001234"} {
		data := []byte("photo of " + id)
		url := avatarURL(general, id+".png", data)

		sha, file := helper.MediaServerFile(id+".png", data)
		assert.Equal(t, testMediaServer+"/"+sha+"/"+file, url, id)
		assert.Regexp(t, `/[0-9a-f]{8}/[A-Za-z0-9_]+\.png$`, url, "%s: a name the gateway keeps as it is", id)
	}
}

func TestAvatarCache(t *testing.T) {
	b := newTestBridge("")
	b.General = &config.Protocol{MediaServerDownload: testMediaServer, MediaDownloadPath: "/srv/media"}
	b.avatars.url["7"] = testMediaServer + "/abc/7.png"

	rmsg := config.Message{UserID: "7"}
	b.attachAvatar(t.Context(), testEntities(), testMessage(&tg.PeerChat{ChatID: testChatID}, nil, ""), &rmsg)
	assert.Equal(t, testMediaServer+"/abc/7.png", rmsg.Avatar, "a cached avatar is linked")

	b.General = &config.Protocol{MediaServerDownload: testMediaServer}
	rmsg = config.Message{UserID: "7"}
	b.attachAvatar(t.Context(), testEntities(), testMessage(&tg.PeerChat{ChatID: testChatID}, nil, ""), &rmsg)
	assert.Empty(t, rmsg.Avatar, "without MediaDownloadPath there are no avatars")
}
