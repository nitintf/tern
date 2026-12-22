vcl 4.1;

# Local stand-in for a CDN edge location. Two copies run (edge-1, edge-2)
# so you can see that each location has its own cache and that a purge
# has to reach every location.
#
# The backend is the redirect service running on your machine (go run,
# port 8081). When it runs in Compose instead, change .host to its
# service name.

backend redirect {
  .host = "host.docker.internal";
  .port = "8081";
  .connect_timeout = 1s;
  .first_byte_timeout = 2s;
}

acl purgers {
  "localhost";
  "127.0.0.1";
  "10.0.0.0"/8;
  "172.16.0.0"/12;
  "192.168.0.0"/16;
}

sub vcl_recv {
  if (req.method == "PURGE") {
    if (client.ip !~ purgers) {
      return (synth(405, "Purge not allowed"));
    }
    return (purge);
  }

  if (req.method != "GET" && req.method != "HEAD") {
    return (pass);
  }

  # Redirects do not depend on cookies; dropping them keeps one cache entry per code.
  unset req.http.Cookie;
  return (hash);
}

sub vcl_backend_response {
  # The redirect service should send Cache-Control. These are fallbacks.
  if (!beresp.http.Cache-Control && !beresp.http.Expires) {
    if (beresp.status == 301 || beresp.status == 302 || beresp.status == 307) {
      set beresp.ttl = 60s;
    } elsif (beresp.status == 404) {
      set beresp.ttl = 10s;
    }
  }

  # Serve a stale copy for up to an hour if the backend is down.
  set beresp.grace = 1h;
}

sub vcl_deliver {
  set resp.http.X-Edge = server.identity;
  if (obj.hits > 0) {
    set resp.http.X-Cache = "HIT";
  } else {
    set resp.http.X-Cache = "MISS";
  }
}
