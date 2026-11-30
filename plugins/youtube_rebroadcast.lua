-- youtube_rebroadcast selects videos from YouTube channels, playlists, or single videos
-- and downloads the audio with yt-dlp. When sponsorblock is on, yt-dlp removes those
-- segments with --sponsorblock-remove after the file is on disk.

-- catalog is the flat { id, date } list from the last refresh.
local catalog = nil
-- catalog_at is the unix time of that refresh. Zero means it has not run.
local catalog_at = 0

-- dials declares the station manifest fields for this plugin.
function dials()
	return {
		-- channel_ids accepts channel ids, @handles, and full URLs.
		-- A URL may be a channel, a playlist, or one video.
		{ key = "channel_ids", type = "string_list", required = true },
		-- sponsorblock turns SponsorBlock cutting on. It defaults to on.
		{ key = "sponsorblock", type = "bool", default = true },
		-- sponsorblock_categories selects which SponsorBlock segments to cut.
		{ key = "sponsorblock_categories", type = "string_list", default = { "sponsor" } },
		-- oldest is the earliest upload date. Nil or omitted allows every date.
		-- A value may be YYYYMMDD, YYYY-MM-DD, or a duration such as 1w, 1mo, or 1y.
		{ key = "oldest", type = "string" },
		-- ready_queue_size is how many captures may be ready or downloading at once.
		{ key = "ready_queue_size", type = "int", default = 2 },
		-- playback_speed is the FFmpeg tempo for this plugin's items.
		-- Filler uses the station playback_speed. Omit or 1 for normal speed.
		-- A trailing x, as in 1.25x, is optional.
		{ key = "playback_speed", type = "rate" },
	}
end

-- video_url reports a link to one watch page, short, or youtu.be id.
local function video_url(value)
	if string.find(value, "youtu%.be/") then
		return true
	end
	if string.find(value, "/watch%?") or string.find(value, "/watch$") then
		return true
	end
	if string.find(value, "/shorts/") or string.find(value, "/embed/") or string.find(value, "/live/") then
		return true
	end
	return false
end

-- playlist_url reports a playlist link that is not also a single watch page.
local function playlist_url(value)
	if video_url(value) then
		return false
	end
	if string.find(value, "/playlist") then
		return true
	end
	if string.find(value, "[%?&]list=") then
		return true
	end
	return false
end

-- channel_tab points a channel home page at its uploads.
-- A tab the URL already names, such as /videos or /streams, is left alone.
local function channel_tab(value)
	local base = string.match(value, "^([^%?#]+)") or value
	local suffix = string.match(value, "([%?#].*)$") or ""
	if string.find(base, "/videos/?$") or string.find(base, "/streams/?$")
		or string.find(base, "/shorts/?$") or string.find(base, "/podcasts/?$") then
		return value
	end
	if string.sub(base, -1) == "/" then
		return base .. "videos" .. suffix
	end
	return base .. "/videos" .. suffix
end

-- source_url accepts a channel id, an @handle, or a full URL.
-- It returns the yt-dlp URL and a kind of "channel", "playlist", or "video".
local function source_url(value)
	if string.find(value, "^https?://") then
		-- A watch page stays one video, even when the query also carries a list id.
		if video_url(value) then
			return value, "video"
		end
		-- Playlist links are already a flat list of videos.
		if playlist_url(value) then
			return value, "playlist"
		end
		return channel_tab(value), "channel"
	end
	-- An @handle is a channel path, not a channel id.
	if string.sub(value, 1, 1) == "@" then
		return "https://www.youtube.com/" .. value .. "/videos", "channel"
	end
	return "https://www.youtube.com/channel/" .. value .. "/videos", "channel"
end

-- oldest_cutoff accepts YYYYMMDD, YYYY-MM-DD, or a duration such as 10d,
-- 1w, 1mo, or 1y. y and mo follow the calendar and are kept apart from the
-- fixed units. m is minutes. Relative ages are measured back from now.
-- Nil and empty mean every upload date is allowed. now is a unix timestamp;
-- omit it to use the current time. The result is YYYYMMDD, or "" when unbounded.
function oldest_cutoff(value, now)
	-- An omitted cutoff must not be sent to the parser.
	if value == nil or value == "" then
		return ""
	end
	return goradio.oldest_cutoff(value, now)
end

-- members_only reports a video the public scan cannot download.
-- subscriber_only is a channel membership. premium_only and private are the same kind of lock.
local function members_only(availability)
	return availability == "subscriber_only" or availability == "premium_only" or availability == "private"
end

-- playlist_row reads one "id<TAB>YYYYMMDD<TAB>availability" line from yt-dlp --print.
-- A missing id is skipped. A missing date is kept as nil so the id can still play.
-- Members-only rows are left out of the catalog.
local function playlist_row(line)
	local id, date, availability = string.match(line, "^([^\t]+)\t([^\t]*)\t?(.*)$")
	-- yt-dlp prints NA when a field is unknown.
	if id == nil or id == "" or id == "NA" then
		return nil
	end
	if members_only(availability) then
		return nil
	end
	if date == "" or date == "NA" then
		date = nil
	end
	return { id = id, date = date }
end

-- list_channels builds one flat list of { id, date } from every source.
-- A channel scan stops at the first video older than the cutoff. A playlist
-- is ordered by its owner, so the date filter keeps walking that list.
local function list_channels(channels, oldest)
	-- Resolve the cutoff once per refresh. "" means do not pass --dateafter.
	local cutoff = oldest_cutoff(oldest)
	local rows = {}
	-- seen drops an id that appears on more than one channel.
	local seen = {}
	-- failure remembers the last channel that produced no rows.
	local failure = nil
	for _, channel in ipairs(channels) do
		local url, kind = source_url(channel)
		local argv = {
			"yt-dlp",
			"--flat-playlist",
			"--ignore-errors",
			"--no-warnings",
			"--print",
			"%(id)s\t%(upload_date)s\t%(availability)s",
		}
		-- A watch URL must not expand into the playlist attached to it.
		if kind == "video" then
			table.insert(argv, "--no-playlist")
		end
		-- A cutoff keeps uploads on or after that day.
		if cutoff ~= "" then
			table.insert(argv, "--dateafter")
			table.insert(argv, cutoff)
			-- Channel uploads are newest first. A playlist is not.
			if kind == "channel" then
				table.insert(argv, "--break-on-reject")
			end
		end
		table.insert(argv, url)
		local result = goradio.exec({ argv = argv, timeout_sec = 180 })
		local stdout = result.stdout or ""
		-- A failed channel with no rows is reported only if nothing else was listed.
		if result.code ~= 0 and stdout == "" then
			failure = result.stderr
		end
		for line in string.gmatch(stdout, "[^\r\n]+") do
			local row = playlist_row(line)
			-- The first copy of an id wins.
			if row and not seen[row.id] then
				seen[row.id] = true
				table.insert(rows, row)
			end
		end
	end
	-- An empty catalog with a recorded failure is a listing error, not an empty channel.
	if #rows == 0 and failure then
		error(failure)
	end
	return rows
end

-- videos caches the flat catalog for half an hour.
-- The caller picks from this list, so every channel is already mixed together.
local function videos(config)
	-- A fresh catalog is reused so each pick does not list the channels again.
	if catalog and os.time() - catalog_at < 1800 then
		return catalog
	end
	catalog = list_channels(config.channel_ids, config.oldest)
	catalog_at = os.time()
	return catalog
end

-- pick chooses a random video that this process has not already submitted.
local function pick(config)
	local entries = videos(config)
	local choices = {}
	for _, entry in ipairs(entries) do
		-- Blocked ids are in the ready queue, downloading, or already played.
		if entry.id and not goradio.is_blocked(entry.id) then
			table.insert(choices, entry)
		end
	end
	-- The caller retries after a short sleep when every id is blocked.
	if #choices == 0 then
		error("no videos available")
	end
	return choices[math.random(#choices)]
end

-- forget removes one id from the cached catalog so a later pick will not choose it.
local function forget(id)
	if catalog == nil or id == nil or id == "" then
		return
	end
	local kept = {}
	for _, entry in ipairs(catalog) do
		if entry.id ~= id then
			table.insert(kept, entry)
		end
	end
	catalog = kept
end

-- video_info loads title, duration, uploader, and thumbnail for one id.
-- This is a metadata call. The audio download happens later in submit.
local function video_info(id)
	local result = goradio.exec({
		argv = {
			"yt-dlp",
			"-J",
			"--no-download",
			"--no-warnings",
			"https://www.youtube.com/watch?v=" .. id,
		},
		timeout_sec = 120,
	})
	if result.code ~= 0 then
		local stderr = result.stderr or ""
		-- A members lock is not a transient failure. Drop the id from this catalog.
		if string.find(stderr, "members", 1, true) then
			forget(id)
		end
		error(stderr)
	end
	local info = goradio.json_decode(result.stdout)
	-- The flat scan can miss a members badge. Drop the id before it is submitted.
	if type(info) == "table" and members_only(info.availability) then
		forget(id)
		error("members-only video " .. id)
	end
	return info
end

-- sponsor_remove_arg is the comma-separated category list for --sponsorblock-remove.
-- An empty list leaves the flag off, so yt-dlp downloads the whole video.
local function sponsor_remove_arg(categories)
	if type(categories) ~= "table" or #categories == 0 then
		return ""
	end
	return table.concat(categories, ",")
end

-- upload_year reads the year from a YYYYMMDD upload or release date.
local function upload_year(info)
	local date = info.upload_date or info.release_date
	if type(date) ~= "string" or string.len(date) < 4 then
		return nil
	end
	return tonumber(string.sub(date, 1, 4))
end

-- video_genre prefers an explicit genre, then the first YouTube category.
local function video_genre(info)
	if type(info.genre) == "string" and info.genre ~= "" then
		return info.genre
	end
	if type(info.categories) == "table" and type(info.categories[1]) == "string" then
		return info.categories[1]
	end
	return ""
end

-- queue_one selects a video and starts its capture.
-- Title, artist, album, genre, year, and cover art are copied onto the song
-- the station shows listeners. submit returns while yt-dlp is still writing.
local function queue_one(config)
	local chosen = pick(config)
	local info = video_info(chosen.id)
	local duration = info.duration or 0
	-- A metadata duration of zero cannot fill the playhead. The host replaces
	-- this with the finished file length after SponsorBlock cuts.
	if duration < 1 then
		error("nothing left to play for " .. tostring(chosen.id))
	end
	local argv = {
		"yt-dlp",
		"-f",
		"bestaudio/best",
		"--no-playlist",
		"--no-warnings",
	}
	-- --sponsorblock-remove runs only after yt-dlp has a file. The host sees
	-- the flag, rewrites "-o -" to a path, and encodes that file to WAV.
	local categories = sponsor_remove_arg(config.sponsorblock_categories)
	if config.sponsorblock and categories ~= "" then
		table.insert(argv, "--sponsorblock-remove")
		table.insert(argv, categories)
	end
	table.insert(argv, "-o")
	table.insert(argv, "-")
	table.insert(argv, "https://www.youtube.com/watch?v=" .. chosen.id)
	goradio.submit({
		id = chosen.id,
		title = info.title or chosen.title or chosen.id,
		artist = info.uploader or info.channel or "YouTube",
		album = info.channel or "",
		genre = video_genre(info),
		year = upload_year(info),
		duration_ms = math.floor(duration * 1000),
		-- playback_speed is this plugin's tempo. The station rate is for filler.
		playback_speed = config.playback_speed,
		-- artwork_url is downloaded by the host. artwork_base64 can be used
		-- instead when the plugin already has the image bytes.
		artwork_url = info.thumbnail or "",
		capture = {
			argv = argv,
			sample_rate = 48000,
		},
	})
end

-- run keeps the ready queue filled from every configured channel.
-- The station plays library filler until the first capture is ready.
function run(config)
	math.randomseed(os.time())
	-- Reject a bad oldest value before the download loop. Nil and empty allow
	-- every date. A relative age is resolved again on each catalog refresh
	-- so "1w" or "1y" stays a rolling window.
	local ok, err = pcall(oldest_cutoff, config.oldest, os.time())
	if not ok then
		goradio.log("error", tostring(err))
		return
	end
	local limit = config.ready_queue_size
	-- A zero or negative queue size would never start a download.
	if limit < 1 then
		limit = 1
	end
	while goradio.running() do
		-- Ready and in-flight captures both count toward the queue size.
		local ahead = goradio.ready_count() + goradio.inflight_count()
		if ahead < limit then
			local ok, err = pcall(queue_one, config)
			-- A failed pick or download waits and then tries another video.
			if not ok then
				goradio.log("error", tostring(err))
				if not goradio.sleep(5) then
					return
				end
			end
		else
			-- The queue is full. Wait for a capture to finish or the station to stop.
			if not goradio.sleep(1) then
				return
			end
		end
	end
end
