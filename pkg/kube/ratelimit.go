package kube

// Client-side rate limits and MR poll concurrency are coupled: the worker
// pool must fit inside Burst, and QPS must absorb steady-state list traffic.
// Keep these constants together; TestMRPollConcurrencyFitsClientBurst enforces
// the inequality so the old comment-only constraint cannot drift.
const clientQPS float32 = 100
const clientBurst = 200
const mrPollConcurrency = 20
