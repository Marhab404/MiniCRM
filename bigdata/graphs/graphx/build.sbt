name := "minicrm-graphx"
version := "0.1.0"
scalaVersion := "2.12.18"

val sparkVersion = "3.5.5"

libraryDependencies ++= Seq(
  "org.apache.spark" %% "spark-core" % sparkVersion % "provided",
  "org.apache.spark" %% "spark-sql" % sparkVersion % "provided",
  "org.apache.spark" %% "spark-graphx" % sparkVersion % "provided",
  "org.scalatest" %% "scalatest" % "3.2.19" % Test
)

scalacOptions ++= Seq("-deprecation", "-feature", "-unchecked")

Test / fork := true
Test / javaOptions ++= Seq("-Xmx1536m", "-XX:+IgnoreUnrecognizedVMOptions")
