# frozen_string_literal: true

# Unofficial Trainline API client for Ruby.
# Not affiliated with Trainline. Endpoint reference: https://maviapi.com/apis/thetrainline

require "json"
require "net/http"
require "uri"

module TrainlineSdk
  VERSION = "0.1.0"
  DEMO_KEY = "mvk_test_playground_5f3c1a8d"

  # An error status answered by the API.
  class ApiError < StandardError
    attr_reader :status, :code

    def initialize(status, code, message)
      super("#{status} #{code}: #{message}")
      @status = status
      @code = code
    end
  end

  class Client
    # With no api_key it uses the MAVIAPI_API_KEY environment variable, then the
    # shared demo key.
    def initialize(api_key: nil, base_url: nil, timeout: 120)
      given = ->(*values) { values.find { |value| value && !value.empty? } }
      @api_key = given.call(api_key, ENV["MAVIAPI_API_KEY"], DEMO_KEY)
      root = given.call(base_url, ENV["MAVIAPI_BASE_URL"], "https://api.maviapi.com")
      @base_url = root.sub(%r{/+\z}, "") + "/v1/sites/thetrainline"
      @timeout = timeout
    end

    # The fare window between two places: the cheapest single (one-way) fare per day, with
    # the cheapest day and price.
    #
    # days is in date order, each day with the departure times of the cheapest trains.
    # Days Trainline holds no fare data for may be missing or come back with date and
    # cheapest_price null.
    #
    # Each successful request uses 5 credits.
    #
    # An answer is kept up to 6 hours and given again to the same request; `age` (or the
    # `Age` header) says how old it is. Send `max_age` in seconds for a younger one, or
    # `max_age=0` to read the site now.
    #
    # Parameters:
    #   from (string): origin, a place or station name (best match is used, as in
    #     /locations) or a Trainline urn code
    #   to (string): destination, a place or station name or a Trainline urn code
    #   date (string): first day of the window, YYYY-MM-DD (UTC); defaults to today
    #   days (integer): number of days to price starting at `date`, 1-14
    #   currency (string): currency of the fares (GBP, EUR, USD, CHF, DKK, SEK or NOK).
    #     One of: GBP, EUR, USD, CHF, DKK, SEK, NOK
    #   limit (integer): Rows in one page, 1 to 200 (default 50)
    #   offset (integer): Rows to skip before the page starts (default 0)
    #   fields (string): Row fields to keep in a list answer, comma separated (at most
    #     50). A dot reaches into an object, or into each object of an array (venue.city).
    #     A name no row has is a 400 that lists the fields a row has
    #   cursor (string): pagination.next_cursor of the previous page, sent with the same
    #     other params: the next page of the same stored copy of the list, so a walk never
    #     skips or repeats a row when the cache refreshes or the site reorders. A cursor
    #     for other params is 400 invalid_cursor; a copy that is gone is 410
    #     cursor_expired (start again without cursor)
    #   max_age (integer): Serve a stored answer only when it was read at most this many
    #     seconds ago (0 to 86400); older, the site is read again. Without it a stored
    #     answer is served up to the operation's x-maviapi-stored-for seconds old. 0 is
    #     refresh=true. Any other value is 400 invalid_max_age
    def fares(**params)
      get("/fares", params, %w[])
    end

    # Trainline stations and places matching a name, best match first, with the urn codes
    # that /fares accepts.
    #
    # Each successful request uses 5 credits.
    #
    # An answer is kept up to 6 hours and given again to the same request; `age` (or the
    # `Age` header) says how old it is. Send `max_age` in seconds for a younger one, or
    # `max_age=0` to read the site now.
    #
    # Parameters:
    #   q (string): search term, a station or place name (e.g. "london", "paris nord")
    #   limit (integer): Rows in one page, 1 to 200 (default 50)
    #   offset (integer): Rows to skip before the page starts (default 0)
    #   fields (string): Row fields to keep in a list answer, comma separated (at most
    #     50). A dot reaches into an object, or into each object of an array (venue.city).
    #     A name no row has is a 400 that lists the fields a row has
    #   cursor (string): pagination.next_cursor of the previous page, sent with the same
    #     other params: the next page of the same stored copy of the list, so a walk never
    #     skips or repeats a row when the cache refreshes or the site reorders. A cursor
    #     for other params is 400 invalid_cursor; a copy that is gone is 410
    #     cursor_expired (start again without cursor)
    #   max_age (integer): Serve a stored answer only when it was read at most this many
    #     seconds ago (0 to 86400); older, the site is read again. Without it a stored
    #     answer is served up to the operation's x-maviapi-stored-for seconds old. 0 is
    #     refresh=true. Any other value is 400 invalid_max_age
    def locations(**params)
      get("/locations", params, %w[])
    end

    private

    def get(path, params, required)
      params = params.transform_keys(&:to_s)
      missing = required.find { |name| params[name].nil? }
      raise ArgumentError, "missing required parameter: #{missing}" if missing

      query = {}
      params.each do |name, value|
        next if value.nil?

        token = "{#{name}}"
        if path.include?(token)
          path = path.sub(token, URI.encode_www_form_component(value.to_s).gsub("+", "%20"))
        else
          query[name] = value.to_s
        end
      end
      uri = URI(@base_url + path)
      uri.query = URI.encode_www_form(query) unless query.empty?
      request = Net::HTTP::Get.new(uri)
      request["Authorization"] = "Bearer #{@api_key}"
      request["Accept"] = "application/json"
      request["User-Agent"] = "trainline-unofficial-sdk/0.1.0 (ruby)"
      response = Net::HTTP.start(uri.hostname, uri.port, use_ssl: uri.scheme == "https", read_timeout: @timeout) do |http|
        http.request(request)
      end
      data = begin
        JSON.parse(response.body.to_s)
      rescue JSON::ParserError
        nil
      end
      return data if response.is_a?(Net::HTTPSuccess)

      detail = data.is_a?(Hash) ? data : {}
      raise ApiError.new(response.code.to_i, detail["error"] || "http_error", detail["message"] || response.body.to_s[0, 200])
    end
  end
end
