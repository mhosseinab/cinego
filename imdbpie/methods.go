// Copyright 2026 IMDbPie Go contributors.
// Derived from IMDbPie, Copyright 2017 Richard O'Dwyer.
// SPDX-License-Identifier: Apache-2.0

package imdbpie

import "context"

// GetName returns the unmodified raw IMDb resource.
func (c *Client) GetName(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_name", ID: id})
}

// GetNameAwards returns the unmodified raw IMDb resource.
func (c *Client) GetNameAwards(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_name_awards", ID: id})
}

// GetNameBio returns the unmodified raw IMDb resource.
func (c *Client) GetNameBio(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_name_bio", ID: id})
}

// GetNameFilmography returns the unmodified raw IMDb resource.
func (c *Client) GetNameFilmography(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_name_filmography", ID: id})
}

// GetNameImages returns the unmodified raw IMDb resource.
func (c *Client) GetNameImages(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_name_images", ID: id})
}

// GetNameKnownFor returns the unmodified raw IMDb resource.
func (c *Client) GetNameKnownFor(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_name_known_for", ID: id})
}

// GetNameNews returns the unmodified raw IMDb resource.
func (c *Client) GetNameNews(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_name_news", ID: id})
}

// GetNameQuotes returns the unmodified raw IMDb resource.
func (c *Client) GetNameQuotes(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_name_quotes", ID: id})
}

// GetNameTrivia returns the unmodified raw IMDb resource.
func (c *Client) GetNameTrivia(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_name_trivia", ID: id})
}

// GetNameVideos returns the unmodified raw IMDb resource.
func (c *Client) GetNameVideos(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_name_videos", ID: id})
}

// GetPopularMovies returns the unmodified raw IMDb resource.
func (c *Client) GetPopularMovies(ctx context.Context) (any, error) {
	return c.Call(ctx, Request{Operation: "get_popular_movies"})
}

// GetPopularShows returns the unmodified raw IMDb resource.
func (c *Client) GetPopularShows(ctx context.Context) (any, error) {
	return c.Call(ctx, Request{Operation: "get_popular_shows"})
}

// GetPopularTitles returns the unmodified raw IMDb resource.
func (c *Client) GetPopularTitles(ctx context.Context) (any, error) {
	return c.Call(ctx, Request{Operation: "get_popular_titles"})
}

// GetTitleAwards returns the unmodified raw IMDb resource.
func (c *Client) GetTitleAwards(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_awards", ID: id})
}

// GetTitleBusiness returns the unmodified raw IMDb resource.
func (c *Client) GetTitleBusiness(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_business", ID: id})
}

// GetTitleCertificates returns the unmodified raw IMDb resource.
func (c *Client) GetTitleCertificates(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_certificates", ID: id})
}

// GetTitleCompanies returns the unmodified raw IMDb resource.
func (c *Client) GetTitleCompanies(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_companies", ID: id})
}

// GetTitleConnections returns the unmodified raw IMDb resource.
func (c *Client) GetTitleConnections(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_connections", ID: id})
}

// GetTitleCrazyCredits returns the unmodified raw IMDb resource.
func (c *Client) GetTitleCrazyCredits(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_crazy_credits", ID: id})
}

// GetTitleCredits returns the unmodified raw IMDb resource.
func (c *Client) GetTitleCredits(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_credits", ID: id})
}

// GetTitleEpisodes returns the unmodified raw IMDb resource.
func (c *Client) GetTitleEpisodes(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_episodes", ID: id})
}

// GetTitleFilmingLocations returns the unmodified raw IMDb resource.
func (c *Client) GetTitleFilmingLocations(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_filming_locations", ID: id})
}

// GetTitleGenres returns the unmodified raw IMDb resource.
func (c *Client) GetTitleGenres(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_genres", ID: id})
}

// GetTitleGoofs returns the unmodified raw IMDb resource.
func (c *Client) GetTitleGoofs(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_goofs", ID: id})
}

// GetTitleImages returns the unmodified raw IMDb resource.
func (c *Client) GetTitleImages(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_images", ID: id})
}

// GetTitleKeywords returns the unmodified raw IMDb resource.
func (c *Client) GetTitleKeywords(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_keywords", ID: id})
}

// GetTitleMetacriticReviews returns the unmodified raw IMDb resource.
func (c *Client) GetTitleMetacriticReviews(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_metacritic_reviews", ID: id})
}

// GetTitleNews returns the unmodified raw IMDb resource.
func (c *Client) GetTitleNews(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_news", ID: id})
}

// GetTitlePlot returns the unmodified raw IMDb resource.
func (c *Client) GetTitlePlot(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_plot", ID: id})
}

// GetTitlePlotSynopsis returns the unmodified raw IMDb resource.
func (c *Client) GetTitlePlotSynopsis(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_plot_synopsis", ID: id})
}

// GetTitlePlotTaglines returns the unmodified raw IMDb resource.
func (c *Client) GetTitlePlotTaglines(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_plot_taglines", ID: id})
}

// GetTitlePrincipals returns the unmodified raw IMDb resource.
func (c *Client) GetTitlePrincipals(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_principals", ID: id})
}

// GetTitleQuotes returns the unmodified raw IMDb resource.
func (c *Client) GetTitleQuotes(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_quotes", ID: id})
}

// GetTitleRatings returns the unmodified raw IMDb resource.
func (c *Client) GetTitleRatings(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_ratings", ID: id})
}

// GetTitleReleases returns the unmodified raw IMDb resource.
func (c *Client) GetTitleReleases(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_releases", ID: id})
}

// GetTitleSimilarities returns the unmodified raw IMDb resource.
func (c *Client) GetTitleSimilarities(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_similarities", ID: id})
}

// GetTitleSoundtracks returns the unmodified raw IMDb resource.
func (c *Client) GetTitleSoundtracks(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_soundtracks", ID: id})
}

// GetTitleTechnical returns the unmodified raw IMDb resource.
func (c *Client) GetTitleTechnical(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_technical", ID: id})
}

// GetTitleTopCrew returns the unmodified raw IMDb resource.
func (c *Client) GetTitleTopCrew(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_top_crew", ID: id})
}

// GetTitleTrivia returns the unmodified raw IMDb resource.
func (c *Client) GetTitleTrivia(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_trivia", ID: id})
}

// GetTitleUserReviews returns the unmodified raw IMDb resource.
func (c *Client) GetTitleUserReviews(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_user_reviews", ID: id})
}

// GetTitleVersions returns the unmodified raw IMDb resource.
func (c *Client) GetTitleVersions(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_versions", ID: id})
}

// GetTitleVideos returns the unmodified raw IMDb resource.
func (c *Client) GetTitleVideos(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_videos", ID: id})
}

// GetTitleWatchOptions returns the unmodified raw IMDb resource.
func (c *Client) GetTitleWatchOptions(ctx context.Context, id string) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_watch_options", ID: id})
}

// GetTitleEpisodesDetailed uses one-based seasons and IMDb's end/start pagination.
// A zero limit selects the upstream default end value of 500.
func (c *Client) GetTitleEpisodesDetailed(ctx context.Context, id string, season, limit int, region string, offset int) (any, error) {
	return c.Call(ctx, Request{Operation: "get_title_episodes_detailed", ID: id, Season: season, Limit: limit, Region: region, Offset: offset})
}
