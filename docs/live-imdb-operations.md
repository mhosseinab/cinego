# Live IMDb operation mapping

All 54 raw operations are available in `cinego live` and the CineGo n8n node. The 13 marked normalized operations are also available through the facade. This table is generated from the pinned upstream source and checked against the compiled binary.

| Operation | Upstream endpoint or behavior | Normalized |
| --- | --- | --- |
| `clear_cache` | `Local client response cache` | — |
| `clear_cached_credentials` | `Local temporary credential cache` | — |
| `get_name` | `/name/{id}/fulldetails` | Yes |
| `get_name_awards` | `/name/{id}/awards` | Yes |
| `get_name_bio` | `/name/{id}/bio` | — |
| `get_name_filmography` | `/name/{id}/filmography` | — |
| `get_name_images` | `/name/{id}/images` | — |
| `get_name_known_for` | `/name/{id}/knownfor` | Yes |
| `get_name_news` | `/name/{id}/news` | — |
| `get_name_quotes` | `/name/{id}/quotes` | — |
| `get_name_trivia` | `/name/{id}/trivia` | — |
| `get_name_videos` | `/name/{id}/videos` | — |
| `get_popular_movies` | `/chart/moviemeter` | — |
| `get_popular_shows` | `/chart/tvmeter` | — |
| `get_popular_titles` | `/chart/titlemeter` | — |
| `get_title` | `/title/{id}/auxiliary (with redirect check)` | Yes |
| `get_title_auxiliary` | `/template/imdb-ios-writable/title-auxiliary-v31.jstl/render` | — |
| `get_title_awards` | `/title/{id}/awards` | — |
| `get_title_business` | `/title/{id}/business` | Yes |
| `get_title_certificates` | `/title/{id}/certificates` | Yes |
| `get_title_companies` | `/title/{id}/companies` | — |
| `get_title_connections` | `/title/{id}/connections` | — |
| `get_title_crazy_credits` | `/title/{id}/crazycredits` | Yes |
| `get_title_credits` | `/title/{id}/fullcredits` | — |
| `get_title_episodes` | `/title/{id}/episodes` | — |
| `get_title_episodes_detailed` | `/template/imdb-ios-writable/tv-episodes-v2.jstl/render` | — |
| `get_title_filming_locations` | `/title/{id}/filminglocations` | Yes |
| `get_title_genres` | `/title/{id}/genres` | — |
| `get_title_goofs` | `/title/{id}/goofs` | — |
| `get_title_images` | `/title/{id}/images` | — |
| `get_title_keywords` | `/title/{id}/keywords` | Yes |
| `get_title_metacritic_reviews` | `/title/{id}/metacritic` | — |
| `get_title_news` | `/title/{id}/news` | — |
| `get_title_plot` | `/title/{id}/plot` | — |
| `get_title_plot_synopsis` | `/title/{id}/plotsynopsis` | — |
| `get_title_plot_taglines` | `/title/{id}/taglines` | — |
| `get_title_principals` | `/title/{id}/principals` | Yes |
| `get_title_quotes` | `/title/{id}/quotes` | — |
| `get_title_ratings` | `/title/{id}/ratings` | — |
| `get_title_releases` | `/title/{id}/releases` | — |
| `get_title_similarities` | `/title/{id}/similarities` | — |
| `get_title_soundtracks` | `/title/{id}/soundtracks` | — |
| `get_title_technical` | `/title/{id}/technical` | — |
| `get_title_top_crew` | `/template/imdb-android-writable/7.3.top-crew.jstl/render` | — |
| `get_title_trivia` | `/title/{id}/trivia` | — |
| `get_title_user_reviews` | `/title/{id}/userreviews` | — |
| `get_title_versions` | `/title/{id}/versions` | — |
| `get_title_videos` | `/title/{id}/videos` | — |
| `get_title_watch_options` | `/title/{id}/watchoptions` | Yes |
| `is_redirection_title` | `Compares returned title/person ID` | — |
| `search_for_name` | `Suggestion CDN /suggests/{first}/{query}.json` | Yes |
| `search_for_title` | `Suggestion CDN /suggests/{first}/{query}.json` | Yes |
| `title_exists` | `/title/{id}/auxiliary` | — |
| `validate_imdb_id` | `Local input validation` | — |

All signed API paths use the configured IMDb API base origin. Search uses the separate public suggestion CDN. Simple title/person endpoint operations perform the original redirect check before fetching the resource.

The mapping confirms implemented client compatibility. It does not claim that every remote endpoint was live-tested or will remain available.
