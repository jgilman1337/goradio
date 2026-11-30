-- youtube_rebroadcast selects videos from one or more YouTube channels,
-- downloads the audio with yt-dlp, and optionally cuts SponsorBlock segments
-- while the file is still downloading.

-- catalog is the flat { id, date } list from the last refresh.
local catalog = nil
-- catalog_at is the unix time of that refresh. Zero means it has not run.
local catalog_at = 0

-- dials declares the station manifest fields for this plugin.
function dials()
	return {
		-- channel_ids is the required list of channel ids, @handles, or URLs.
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
	}
end

-- channel_url accepts a channel id, an @handle, or a full URL.
-- The result is the /videos tab, which is the flat playlist yt-dlp lists.
local function channel_url(value)
	-- A full URL is used as given, with /videos appended when it is missing.
	if string.find(value, "^https?://") then
		-- The tab is already present.
		if string.sub(value, -7) == "/videos" then
			return value
		end
		-- Keep a single slash before the tab name.
		if string.sub(value, -1) == "/" then
			return value .. "videos"
		end
		return value .. "/videos"
	end
	-- An @handle is a channel path, not a channel id.
	if string.sub(value, 1, 1) == "@" then
		return "https://www.youtube.com/" .. value .. "/videos"
	end
	return "https://www.youtube.com/channel/" .. value .. "/videos"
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

-- list_channels builds one flat list of { id, date } from every channel.
-- Each channel is its own flat playlist so --break-on-reject stops that
-- channel only. The rows are then one catalog the picker chooses from.
local function list_channels(channels, oldest)
	-- Resolve the cutoff once per refresh. "" means do not pass --dateafter.
	local cutoff = oldest_cutoff(oldest)
	local rows = {}
	-- seen drops an id that appears on more than one channel.
	local seen = {}
	-- failure remembers the last channel that produced no rows.
	local failure = nil
	for _, channel in ipairs(channels) do
		local argv = {
			"yt-dlp",
			"--flat-playlist",
			"--ignore-errors",
			"--no-warnings",
			"--print",
			"%(id)s\t%(upload_date)s\t%(availability)s",
		}
		-- A cutoff keeps uploads on or after that day and stops once they are older.
		if cutoff ~= "" then
			table.insert(argv, "--dateafter")
			table.insert(argv, cutoff)
			table.insert(argv, "--break-on-reject")
		end
		table.insert(argv, channel_url(channel))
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

-- merge_segments sorts and collapses overlapping SponsorBlock ranges.
-- Each range is { start_seconds, end_seconds }.
local function merge_segments(raw)
	table.sort(raw, function(a, b)
		return a[1] < b[1]
	end)
	local merged = {}
	for _, seg in ipairs(raw) do
		-- A gap starts a new range.
		if #merged == 0 or seg[1] > merged[#merged][2] then
			table.insert(merged, { seg[1], seg[2] })
		-- An overlap extends the current range.
		elseif seg[2] > merged[#merged][2] then
			merged[#merged][2] = seg[2]
		end
	end
	return merged
end

-- sponsor_segments returns merged ranges for the configured categories.
-- A video with no segments is an empty list, not an error.
local function sponsor_segments(id, categories)
	local query = "https://sponsor.ajay.app/api/skipSegments?videoID=" .. goradio.url_escape(id)
	for _, category in ipairs(categories) do
		query = query .. "&category=" .. goradio.url_escape(category)
	end
	local body, status = goradio.http_get(query)
	-- 404 means SponsorBlock has nothing for this video.
	if status == 404 then
		return {}
	end
	if status ~= 200 then
		error("sponsorblock status " .. tostring(status))
	end
	local decoded = goradio.json_decode(body)
	local raw = {}
	-- Each item carries one [start, end] pair in seconds.
	if type(decoded) == "table" then
		for _, item in ipairs(decoded) do
			if type(item.segment) == "table" and item.segment[1] and item.segment[2] then
				table.insert(raw, { item.segment[1], item.segment[2] })
			end
		end
	end
	return merge_segments(raw)
end

-- cut_filter builds an aselect expression that drops every merged range.
-- An empty filter leaves the audio intact.
local function cut_filter(segments)
	if #segments == 0 then
		return ""
	end
	local parts = {}
	for _, seg in ipairs(segments) do
		table.insert(parts, string.format("between(t,%.3f,%.3f)", seg[1], seg[2]))
	end
	-- asetpts rebuilds timestamps so the kept audio plays without gaps.
	return "aselect='not(" .. table.concat(parts, "+") .. ")',asetpts=N/SR/TB"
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
	local segments = {}
	-- Sponsor lookups are skipped when the dial is off.
	if config.sponsorblock then
		segments = sponsor_segments(chosen.id, config.sponsorblock_categories)
	end
	-- Playable length is the video duration minus every cut range.
	local removed = 0
	for _, seg in ipairs(segments) do
		removed = removed + (seg[2] - seg[1])
	end
	local playable = duration - removed
	-- A video that is entirely sponsors cannot be queued.
	if playable < 1 then
		error("nothing left to play for " .. tostring(chosen.id))
	end
	local filter = ""
	if config.sponsorblock then
		filter = cut_filter(segments)
	end
	goradio.submit({
		id = chosen.id,
		title = info.title or chosen.title or chosen.id,
		artist = info.uploader or info.channel or "YouTube",
		album = info.channel or "",
		genre = video_genre(info),
		year = upload_year(info),
		duration_ms = math.floor(playable * 1000),
		-- artwork_url is downloaded by the host. artwork_base64 can be used
		-- instead when the plugin already has the image bytes.
		artwork_url = info.thumbnail or "",
		capture = {
			-- Stdout is the audio stream. The host encodes it to a WAV file.
			argv = {
				"yt-dlp",
				"-f",
				"bestaudio/best",
				"--no-playlist",
				"--no-warnings",
				"-o",
				"-",
				"https://www.youtube.com/watch?v=" .. chosen.id,
			},
			ffmpeg_filter = filter,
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
