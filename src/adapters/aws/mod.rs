pub mod cache;
pub mod client;
pub mod cloudwatch;
pub mod eventbridge;
pub mod s3;
pub mod secrets;
pub mod sns;
pub mod sqs;

pub use cache::ClientCache;
pub use client::{is_local_endpoint, normalize_endpoint_url};
pub use cloudwatch::CloudWatchAdapter;
pub use eventbridge::EventBridgeAdapter;
pub use s3::S3Adapter;
pub use secrets::SecretsAdapter;
pub use sns::SnsAdapter;
pub use sqs::SqsAdapter;
