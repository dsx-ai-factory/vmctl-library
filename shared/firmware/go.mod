module github.com/nvidia-dev/vmctl/shared/firmware

go 1.26.10

require github.com/nvidia-dev/vmctl v0.0.0

replace github.com/nvidia-dev/vmctl => ../../deps/vmctl

require github.com/nvidia-dev/vmctl/shared/mlx5 v0.0.0

replace github.com/nvidia-dev/vmctl/shared/mlx5 => ../mlx5
